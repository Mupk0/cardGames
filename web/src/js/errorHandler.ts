// Error Handler module
// Centralized error handling, logging, and reporting

import { t } from "../i18n/i18n";
import { log } from "./utils";
import { showError, showWarning } from "./notifications";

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

export type ErrorContext = Record<string, unknown>;

export interface ErrorRecord {
    id: string;
    timestamp: string;
    message: string;
    stack?: string;
    category: string;
    severity: string;
    context: ErrorContext;
    userAgent: string;
    url: string;
}

// Error storage for reporting
const errorLog: ErrorRecord[] = [];
const MAX_ERROR_LOG_SIZE = 100;

/**
 * Creates a structured error object
 * @param {Error|string} error - The error object or message
 * @param {string} category - Error category
 * @param {string} severity - Error severity
 * @param {object} context - Additional context (user ID, game ID, etc.)
 * @returns {object} Structured error object
 */
function createErrorObject(error: unknown, category: string, severity: string, context: ErrorContext): ErrorRecord {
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
function logError(errorObj: ErrorRecord) {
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
function getUserFriendlyMessage(errorObj: ErrorRecord) {
    const { category, message } = errorObj;
    
    // Network errors
    if (category === ErrorCategory.NETWORK) {
        if (message.includes('Failed to fetch') || message.includes('NetworkError')) {
            return t("error.networkFailed");
        }
        if (message.includes('timeout')) {
            return t("error.requestTimeout");
        }
        if (message.includes('WebSocket')) {
            return t("error.websocketLost");
        }
        return t("error.networkGeneric");
    }
    
    // Authentication errors
    if (category === ErrorCategory.AUTHENTICATION) {
        if (message.includes('expired') || message.includes('token')) {
            return t("error.sessionExpired");
        }
        if (message.includes('unauthorized') || message.includes('forbidden')) {
            return t("error.authFailed");
        }
        return t("error.authGeneric");
    }
    
    // Validation errors
    if (category === ErrorCategory.VALIDATION) {
        return message || t("error.validationGeneric");
    }
    
    // Game logic errors
    if (category === ErrorCategory.GAME_LOGIC) {
        return message || t("error.gameGeneric");
    }
    
    // Rendering errors
    if (category === ErrorCategory.RENDERING) {
        return t("error.renderGeneric");
    }
    
    // Default: return original message or generic error
    return message || t("error.unexpected");
}

/**
 * Handles an error with appropriate actions
 * @param {Error|string} error - The error object or message
 * @param {string} category - Error category
 * @param {string} severity - Error severity
 * @param {object} context - Additional context
 * @param {boolean} showToUser - Whether to show error to user
 */
export function handleError(error: unknown, category: string = ErrorCategory.UNKNOWN, severity: string = ErrorSeverity.MEDIUM, context: ErrorContext = {}, showToUser = true) {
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
function reportError(errorObj: ErrorRecord) {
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
export function withErrorHandling<A extends unknown[], R>(
    fn: (...args: A) => R | Promise<R>,
    category: string = ErrorCategory.UNKNOWN,
    context: ErrorContext = {}
) {
    return async (...args: A): Promise<R> => {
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
export function withErrorBoundary<A extends unknown[], R>(renderFn: (...args: A) => R, componentName = 'Component') {
    return (...args: A): R | HTMLElement => {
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
function createErrorFallback(componentName: string) {
    const fallback = document.createElement('div');
    fallback.className = 'error-fallback';
    fallback.innerHTML = `
        <div class="error-fallback-icon">⚠️</div>
        <div class="error-fallback-title">${t("error.renderFallbackTitle", { component: componentName })}</div>
        <div class="error-fallback-message">${t("error.renderFallbackBody")}</div>
    `;
    return fallback;
}

