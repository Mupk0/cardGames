// Notifications module
// Provides toast notification system to replace alert() calls

const DEFAULT_DURATION = 4000; // 4 seconds
const TOAST_CONTAINER_ID = 'toast-container';

// Notification types
export const NotificationType = {
    SUCCESS: 'success',
    ERROR: 'error',
    WARNING: 'warning',
    INFO: 'info'
};

// Icons for each notification type
const ICONS = {
    [NotificationType.SUCCESS]: '✅',
    [NotificationType.ERROR]: '❌',
    [NotificationType.WARNING]: '⚠️',
    [NotificationType.INFO]: 'ℹ️'
};

// Colors for each notification type
const COLORS = {
    [NotificationType.SUCCESS]: '#10b981',
    [NotificationType.ERROR]: '#ef4444',
    [NotificationType.WARNING]: '#f59e0b',
    [NotificationType.INFO]: '#3b82f6'
};

/**
 * Creates the toast container if it doesn't exist
 */
function ensureToastContainer() {
    let container = document.getElementById(TOAST_CONTAINER_ID);
    if (!container) {
        container = document.createElement('div');
        container.id = TOAST_CONTAINER_ID;
        container.className = 'toast-container';
        document.body.appendChild(container);
    }
    return container;
}

/**
 * Creates a toast notification element
 * @param {string} message - The message to display
 * @param {string} type - Notification type (success, error, warning, info)
 * @param {number} duration - Duration in milliseconds (0 = no auto-dismiss)
 * @returns {HTMLElement} The toast element
 */
function createToast(message, type = NotificationType.INFO, duration = DEFAULT_DURATION) {
    const toast = document.createElement('div');
    toast.className = `toast toast-${type}`;
    toast.setAttribute('role', 'alert');
    toast.setAttribute('aria-live', type === NotificationType.ERROR ? 'assertive' : 'polite');
    
    // Toast content
    const icon = document.createElement('span');
    icon.className = 'toast-icon';
    icon.textContent = ICONS[type] || ICONS[NotificationType.INFO];
    icon.setAttribute('aria-hidden', 'true');
    
    const messageEl = document.createElement('span');
    messageEl.className = 'toast-message';
    messageEl.textContent = message;
    
    const closeBtn = document.createElement('button');
    closeBtn.className = 'toast-close';
    closeBtn.innerHTML = '×';
    closeBtn.setAttribute('aria-label', 'Close notification');
    closeBtn.onclick = () => dismissToast(toast);
    
    toast.appendChild(icon);
    toast.appendChild(messageEl);
    toast.appendChild(closeBtn);
    
    // Set color based on type
    toast.style.borderLeftColor = COLORS[type] || COLORS[NotificationType.INFO];
    
    return toast;
}

/**
 * Shows a toast notification
 * @param {string} message - The message to display
 * @param {string} type - Notification type (success, error, warning, info)
 * @param {number} duration - Duration in milliseconds (0 = no auto-dismiss)
 */
export function showToast(message, type = NotificationType.INFO, duration = DEFAULT_DURATION) {
    if (!message) return;
    
    const container = ensureToastContainer();
    const toast = createToast(message, type, duration);
    
    // Add to container
    container.appendChild(toast);
    
    // Trigger animation
    requestAnimationFrame(() => {
        toast.classList.add('toast-show');
    });
    
    // Auto-dismiss if duration is set
    if (duration > 0) {
        setTimeout(() => {
            dismissToast(toast);
        }, duration);
    }
    
    return toast;
}

/**
 * Dismisses a toast notification
 * @param {HTMLElement} toast - The toast element to dismiss
 */
function dismissToast(toast) {
    if (!toast || !toast.parentNode) return;
    
    toast.classList.remove('toast-show');
    toast.classList.add('toast-hide');
    
    // Remove from DOM after animation
    setTimeout(() => {
        if (toast.parentNode) {
            toast.parentNode.removeChild(toast);
        }
    }, 300); // Match CSS animation duration
}

/**
 * Convenience functions for different notification types
 */
export function showSuccess(message, duration = DEFAULT_DURATION) {
    return showToast(message, NotificationType.SUCCESS, duration);
}

export function showError(message, duration = DEFAULT_DURATION) {
    return showToast(message, NotificationType.ERROR, duration);
}

export function showWarning(message, duration = DEFAULT_DURATION) {
    return showToast(message, NotificationType.WARNING, duration);
}

export function showInfo(message, duration = DEFAULT_DURATION) {
    return showToast(message, NotificationType.INFO, duration);
}

/**
 * Dismisses all toast notifications
 */
export function dismissAll() {
    const container = document.getElementById(TOAST_CONTAINER_ID);
    if (!container) return;
    
    const toasts = container.querySelectorAll('.toast');
    toasts.forEach(toast => dismissToast(toast));
}

