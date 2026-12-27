// WebSocket Retry Logic module
// Handles reconnection logic with exponential backoff

import { t } from "../i18n/i18n";
import { state } from "./state";
import { handleError, ErrorCategory, ErrorSeverity } from "./errorHandler";
import { showWarning, showInfo } from "./notifications";

// Retry configuration
const RETRY_CONFIG = {
    maxAttempts: 10, // before the player is told; after that every maxDelay
    initialDelay: 1000, // 1 second
    maxDelay: 30000, // 30 seconds
    backoffMultiplier: 2,
    reconnectGracePeriod: 3000 // 3 seconds before first retry
};

let retryAttempts = 0;
let retryTimeoutId: ReturnType<typeof setTimeout> | null = null;
let isRetrying = false;

/**
 * Calculates delay for next retry attempt using exponential backoff
 * @param {number} attempt - Current attempt number (0-indexed)
 * @returns {number} Delay in milliseconds
 */
function calculateRetryDelay(attempt: number) {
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
 * Attempts to reconnect WebSocket with exponential backoff, until it succeeds or resetRetryState is called
 * @param {Function} connectFn - Function to establish WebSocket connection
 * @param {Function} onSuccess - Callback when connection succeeds
 * @param {Function} onFailure - Called once, after maxAttempts
 */
export function retryConnection(
    connectFn: () => void,
    onSuccess?: () => void,
    onFailure?: (error: Error) => void
) {
    if (isRetrying) {
        return; // Already retrying
    }
    
    if (retryAttempts === RETRY_CONFIG.maxAttempts) {
        // The player has waited long enough to be told. The attempts go on quietly.
        const error = new Error(`Failed to reconnect after ${RETRY_CONFIG.maxAttempts} attempts`);
        handleError(
            error,
            ErrorCategory.NETWORK,
            ErrorSeverity.HIGH,
            { retryAttempts: RETRY_CONFIG.maxAttempts },
            true
        );
        onFailure?.(error);
    }
    
    isRetrying = true;
    const delay = retryAttempts === 0 
        ? RETRY_CONFIG.reconnectGracePeriod 
        : calculateRetryDelay(retryAttempts - 1);
    
    console.debug(`🔄 Retry attempt ${retryAttempts + 1}/${RETRY_CONFIG.maxAttempts} in ${delay}ms...`);
    
    if (retryAttempts > 0 && retryAttempts < RETRY_CONFIG.maxAttempts) {
        showWarning(
            t("ws.reconnecting", {
                current: retryAttempts + 1,
                max: RETRY_CONFIG.maxAttempts,
            }),
            2000
        );
    }
    
    retryTimeoutId = setTimeout(() => {
        const attempt = ++retryAttempts; // reset as soon as the connection opens
        isRetrying = false; // connectFn schedules the next attempt itself if it fails
        
        try {
            connectFn();
            
            // Check if connection was successful after a short delay
            setTimeout(() => {
                if (state.socket && state.socket.readyState === WebSocket.OPEN) {
                    // Connection successful
                    console.debug(`✅ Reconnected successfully after ${attempt} attempt(s)`);
                    showInfo(t("ws.restored"), 3000);
                    resetRetryState();
                    
                    if (onSuccess) {
                        onSuccess();
                    }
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
