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

// Icons for each notification type: paths in a square of 24
const ICONS = {
    [NotificationType.SUCCESS]: 'M4 13l5 5L20 7',
    [NotificationType.ERROR]: 'M12 3a9 9 0 1 0 0 18a9 9 0 0 0 0-18M9 9l6 6M15 9l-6 6',
    [NotificationType.WARNING]: 'M12 3L2 20h20zM12 10v4M12 17v.1',
    [NotificationType.INFO]: 'M12 3a9 9 0 1 0 0 18a9 9 0 0 0 0-18M12 11v5M12 8v.1'
};

function createIcon(type: string): SVGSVGElement {
    const icon = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    icon.setAttribute('class', 'icon');
    icon.setAttribute('viewBox', '0 0 24 24');
    icon.setAttribute('aria-hidden', 'true');
    const path = document.createElementNS(icon.namespaceURI, 'path');
    path.setAttribute('d', ICONS[type] || ICONS[NotificationType.INFO]);
    icon.append(path);
    return icon;
}

/**
 * Creates the toast container if it doesn't exist
 */
function ensureToastContainer() {
    let container = document.getElementById(TOAST_CONTAINER_ID);
    if (!container) {
        container = document.createElement('div');
        container.id = TOAST_CONTAINER_ID;
        container.className = 'toast-container';
    }
    // An open dialog covers everything that is not in it
    const parent = [...document.querySelectorAll("dialog[open]")].at(-1) ?? document.body;
    if (container.parentElement !== parent) {
        parent.appendChild(container);
        parent.addEventListener("close", leaveDialog, { once: true });
    }
    return container;
}

/** The messages are not over yet when their dialog is closed. */
function leaveDialog() {
    const container = document.getElementById(TOAST_CONTAINER_ID);
    if (container) document.body.appendChild(container);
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
    const messageEl = document.createElement('span');
    messageEl.className = 'toast-message';
    messageEl.textContent = message;
    
    const closeBtn = document.createElement('button');
    closeBtn.className = 'toast-close';
    closeBtn.innerHTML = '×';
    closeBtn.setAttribute("aria-label", t("notify.closeAria"));
    closeBtn.onclick = () => dismissToast(toast);
    
    toast.appendChild(createIcon(type));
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
