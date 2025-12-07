// Error Handler module
// Centralized error handling, logging, and reporting

import {log} from './utils.js';
import {showError, showWarning} from './notifications.js';

// Error categories
export const ErrorCategory = {
    NETWORK: 'network',
    AUTHENTICATION: 'authentication',
    VALIDATION: 'validation',
    GAME_LOGIC: 'game_logic',
    RENDERING: 'rendering',
    UNKNOWN: 'unknown'
};

// Error severity levels
export const ErrorSeverity = {
    LOW: 'low',
    MEDIUM: 'medium',
    HIGH: 'high',
    CRITICAL: 'critical'
};

// Error storage for reporting
const errorLog = [];
const MAX_ERROR_LOG_SIZE = 100;

/**
 * Creates a structured error object
 * @param {Error|string} error - The error object or message
 * @param {string} category - Error category
 * @param {string} severity - Error severity
 * @param {object} context - Additional context (user ID, game ID, etc.)
 * @returns {object} Structured error object
 */
function createErrorObject(error, category = ErrorCategory.UNKNOWN, severity = ErrorSeverity.MEDIUM, context = {}) {
    return {
        id: generateErrorId(),
        timestamp: new Date().toISOString(),
        message: error instanceof Error ? error.message : String(error),
        stack: error instanceof Error ? error.stack : undefined,
        category,
        severity,
        context,
        userAgent: navigator.userAgent,
        url: window.location.href
    };
}

/**
 * Generates a unique error ID
 * @returns {string} Error ID
 */
function generateErrorId() {
    return `err_${Date.now()}_${Math.random().toString(36).substring(2, 9)}`;
}

/**
 * Logs error to console and error log
 * @param {object} errorObj - Structured error object
 */
function logError(errorObj) {
    // Log to console with appropriate level
    const logMessage = `[${errorObj.category.toUpperCase()}] ${errorObj.message}`;
    
    switch (errorObj.severity) {
        case ErrorSeverity.CRITICAL:
        case ErrorSeverity.HIGH:
            console.error(logMessage, errorObj);
            break;
        case ErrorSeverity.MEDIUM:
            console.warn(logMessage, errorObj);
            break;
        default:
            console.info(logMessage, errorObj);
    }
    
    // Add to error log
    errorLog.push(errorObj);
    
    // Keep log size manageable
    if (errorLog.length > MAX_ERROR_LOG_SIZE) {
        errorLog.shift();
    }
    
    // Log to application log
    log(`❌ Error [${errorObj.id}]: ${errorObj.message}`);
}

/**
 * Gets user-friendly error message
 * @param {object} errorObj - Structured error object
 * @returns {string} User-friendly message
 */
function getUserFriendlyMessage(errorObj) {
    const { category, message } = errorObj;
    
    // Network errors
    if (category === ErrorCategory.NETWORK) {
        if (message.includes('Failed to fetch') || message.includes('NetworkError')) {
            return 'Network connection failed. Please check your internet connection.';
        }
        if (message.includes('timeout')) {
            return 'Request timed out. Please try again.';
        }
        if (message.includes('WebSocket')) {
            return 'Connection lost. Attempting to reconnect...';
        }
        return 'Network error occurred. Please try again.';
    }
    
    // Authentication errors
    if (category === ErrorCategory.AUTHENTICATION) {
        if (message.includes('expired') || message.includes('token')) {
            return 'Your session has expired. Please log in again.';
        }
        if (message.includes('unauthorized') || message.includes('forbidden')) {
            return 'Authentication failed. Please log in again.';
        }
        return 'Authentication error. Please log in again.';
    }
    
    // Validation errors
    if (category === ErrorCategory.VALIDATION) {
        return message || 'Invalid input. Please check your data.';
    }
    
    // Game logic errors
    if (category === ErrorCategory.GAME_LOGIC) {
        return message || 'Game action failed. Please try again.';
    }
    
    // Rendering errors
    if (category === ErrorCategory.RENDERING) {
        return 'Display error occurred. The page may need to be refreshed.';
    }
    
    // Default: return original message or generic error
    return message || 'An unexpected error occurred. Please try again.';
}

/**
 * Handles an error with appropriate actions
 * @param {Error|string} error - The error object or message
 * @param {string} category - Error category
 * @param {string} severity - Error severity
 * @param {object} context - Additional context
 * @param {boolean} showToUser - Whether to show error to user
 */
export function handleError(error, category = ErrorCategory.UNKNOWN, severity = ErrorSeverity.MEDIUM, context = {}, showToUser = true) {
    const errorObj = createErrorObject(error, category, severity, context);
    
    // Log error
    logError(errorObj);
    
    // Show to user if requested
    if (showToUser) {
        const userMessage = getUserFriendlyMessage(errorObj);
        
        // Use appropriate notification type based on severity
        if (severity === ErrorSeverity.CRITICAL || severity === ErrorSeverity.HIGH) {
            showError(userMessage, 6000); // Show longer for critical errors
        } else if (severity === ErrorSeverity.MEDIUM) {
            showWarning(userMessage);
        } else {
            showWarning(userMessage, 3000); // Shorter for low severity
        }
    }
    
    // Report critical errors (could send to error tracking service)
    if (severity === ErrorSeverity.CRITICAL) {
        reportError(errorObj);
    }
    
    return errorObj;
}

/**
 * Reports error to external service (placeholder for future implementation)
 * @param {object} errorObj - Structured error object
 */
function reportError(errorObj) {
    // TODO: Integrate with error tracking service (Sentry, LogRocket, etc.)
    // For now, just log to console
    console.error('Critical error reported:', errorObj);
    
    // Could send to backend:
    // fetch('/api/errors', {
    //     method: 'POST',
    //     headers: { 'Content-Type': 'application/json' },
    //     body: JSON.stringify(errorObj)
    // }).catch(err => console.error('Failed to report error:', err));
}

/**
 * Wraps async function with error handling
 * @param {Function} fn - Async function to wrap
 * @param {string} category - Error category
 * @param {object} context - Additional context
 * @returns {Function} Wrapped function
 */
export function withErrorHandling(fn, category = ErrorCategory.UNKNOWN, context = {}) {
    return async (...args) => {
        try {
            return await fn(...args);
        } catch (error) {
            handleError(error, category, ErrorSeverity.MEDIUM, context, true);
            throw error; // Re-throw to allow caller to handle if needed
        }
    };
}

/**
 * Sets up global error handlers
 */
export function setupGlobalErrorHandlers() {
    // Handle unhandled promise rejections
    window.addEventListener('unhandledrejection', (event) => {
        handleError(
            event.reason,
            ErrorCategory.UNKNOWN,
            ErrorSeverity.HIGH,
            { type: 'unhandledrejection' },
            true
        );
        // Prevent default browser error handling
        event.preventDefault();
    });
    
    // Handle global errors
    window.addEventListener('error', (event) => {
        handleError(
            event.error || event.message,
            ErrorCategory.RENDERING,
            ErrorSeverity.HIGH,
            {
                type: 'global_error',
                filename: event.filename,
                lineno: event.lineno,
                colno: event.colno
            },
            true
        );
    });
}

/**
 * Error boundary for rendering errors
 * Wraps a rendering function to catch and handle errors gracefully
 * @param {Function} renderFn - Rendering function
 * @param {string} componentName - Name of the component being rendered
 * @returns {Function} Wrapped rendering function
 */
export function withErrorBoundary(renderFn, componentName = 'Component') {
    return (...args) => {
        try {
            return renderFn(...args);
        } catch (error) {
            handleError(
                error,
                ErrorCategory.RENDERING,
                ErrorSeverity.HIGH,
                { component: componentName },
                true
            );
            
            // Return fallback UI
            return createErrorFallback(componentName);
        }
    };
}

/**
 * Creates a fallback UI element when rendering fails
 * @param {string} componentName - Name of the component
 * @returns {HTMLElement} Fallback element
 */
function createErrorFallback(componentName) {
    const fallback = document.createElement('div');
    fallback.className = 'error-fallback';
    fallback.innerHTML = `
        <div class="error-fallback-icon">⚠️</div>
        <div class="error-fallback-title">Error rendering ${componentName}</div>
        <div class="error-fallback-message">Please refresh the page if the problem persists.</div>
    `;
    return fallback;
}

