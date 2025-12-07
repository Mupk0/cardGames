// WebSocket Retry Logic module
// Handles reconnection logic with exponential backoff

import { state } from './state.js';
import { log } from './utils.js';
import { handleError, ErrorCategory, ErrorSeverity } from './errorHandler.js';
import { showWarning, showInfo } from './notifications.js';

// Retry configuration
const RETRY_CONFIG = {
    maxAttempts: 5,
    initialDelay: 1000, // 1 second
    maxDelay: 30000, // 30 seconds
    backoffMultiplier: 2,
    reconnectGracePeriod: 3000 // 3 seconds before first retry
};

let retryAttempts = 0;
let retryTimeoutId = null;
let isRetrying = false;

/**
 * Calculates delay for next retry attempt using exponential backoff
 * @param {number} attempt - Current attempt number (0-indexed)
 * @returns {number} Delay in milliseconds
 */
function calculateRetryDelay(attempt) {
    const delay = RETRY_CONFIG.initialDelay * Math.pow(RETRY_CONFIG.backoffMultiplier, attempt);
    return Math.min(delay, RETRY_CONFIG.maxDelay);
}

/**
 * Resets retry state
 */
export function resetRetryState() {
    retryAttempts = 0;
    isRetrying = false;
    if (retryTimeoutId) {
        clearTimeout(retryTimeoutId);
        retryTimeoutId = null;
    }
}

/**
 * Attempts to reconnect WebSocket with exponential backoff
 * @param {Function} connectFn - Function to establish WebSocket connection
 * @param {Function} onSuccess - Callback when connection succeeds
 * @param {Function} onFailure - Callback when all retries are exhausted
 */
export function retryConnection(connectFn, onSuccess, onFailure) {
    if (isRetrying) {
        return; // Already retrying
    }
    
    if (retryAttempts >= RETRY_CONFIG.maxAttempts) {
        // All retries exhausted
        isRetrying = false;
        retryAttempts = 0;
        
        const error = new Error(`Failed to reconnect after ${RETRY_CONFIG.maxAttempts} attempts`);
        handleError(
            error,
            ErrorCategory.NETWORK,
            ErrorSeverity.HIGH,
            { retryAttempts: RETRY_CONFIG.maxAttempts },
            true
        );
        
        if (onFailure) {
            onFailure(error);
        }
        return;
    }
    
    isRetrying = true;
    const delay = retryAttempts === 0 
        ? RETRY_CONFIG.reconnectGracePeriod 
        : calculateRetryDelay(retryAttempts - 1);
    
    log(`🔄 Retry attempt ${retryAttempts + 1}/${RETRY_CONFIG.maxAttempts} in ${delay}ms...`);
    
    if (retryAttempts > 0) {
        showWarning(
            `Reconnecting... (${retryAttempts + 1}/${RETRY_CONFIG.maxAttempts})`,
            2000
        );
    }
    
    retryTimeoutId = setTimeout(() => {
        retryAttempts++;
        
        try {
            connectFn();
            
            // Check if connection was successful after a short delay
            setTimeout(() => {
                if (state.socket && state.socket.readyState === WebSocket.OPEN) {
                    // Connection successful
                    log(`✅ Reconnected successfully after ${retryAttempts} attempt(s)`);
                    showInfo('Connection restored!', 3000);
                    resetRetryState();
                    
                    if (onSuccess) {
                        onSuccess();
                    }
                } else {
                    // Connection failed, retry again
                    retryConnection(connectFn, onSuccess, onFailure);
                }
            }, 1000);
            
        } catch (error) {
            handleError(
                error,
                ErrorCategory.NETWORK,
                ErrorSeverity.MEDIUM,
                { retryAttempt: retryAttempts },
                false // Don't show notification for each retry attempt
            );
            
            // Retry again
            retryConnection(connectFn, onSuccess, onFailure);
        }
    }, delay);
}

/**
 * Gets current retry status
 * @returns {object} Retry status information
 */
export function getRetryStatus() {
    return {
        isRetrying,
        attempts: retryAttempts,
        maxAttempts: RETRY_CONFIG.maxAttempts,
        nextRetryIn: retryTimeoutId ? calculateRetryDelay(retryAttempts) : null
    };
}

