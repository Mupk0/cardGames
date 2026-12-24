// Notifications module
// Provides toast notification system to replace alert() calls

import { t } from "../i18n/i18n";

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
 * @returns {HTMLElement} The toast element
 */
function createToast(message: string, type = NotificationType.INFO) {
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
    closeBtn.setAttribute("aria-label", t("notify.closeAria"));
    closeBtn.onclick = () => dismissToast(toast);
    
    toast.appendChild(icon);
    toast.appendChild(messageEl);
    toast.appendChild(closeBtn);

    return toast;
}

/**
 * Shows a toast notification
 * @param {string} message - The message to display
 * @param {string} type - Notification type (success, error, warning, info)
 * @param {number} duration - Duration in milliseconds (0 = no auto-dismiss)
 */
export function showToast(message: string, type = NotificationType.INFO, duration = DEFAULT_DURATION) {
    if (!message) return;
    
    const container = ensureToastContainer();
    const toast = createToast(message, type);
    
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
function dismissToast(toast: HTMLElement) {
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
export function showSuccess(message: string, duration = DEFAULT_DURATION) {
    return showToast(message, NotificationType.SUCCESS, duration);
}

export function showError(message: string, duration = DEFAULT_DURATION) {
    return showToast(message, NotificationType.ERROR, duration);
}

export function showWarning(message: string, duration = DEFAULT_DURATION) {
    return showToast(message, NotificationType.WARNING, duration);
}

export function showInfo(message: string, duration = DEFAULT_DURATION) {
    return showToast(message, NotificationType.INFO, duration);
}
