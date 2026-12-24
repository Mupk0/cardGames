// Loading state management module
// Provides utilities for showing loading spinners, disabling buttons, and preventing double-submission

import { t } from "../i18n/i18n";

/**
 * Button state manager to prevent double-submission
 */
interface ButtonState {
    originalText: string | null;
    originalDisabled: boolean;
    spinnerId: string | null;
}

class ButtonStateManager {
    private activeButtons = new Map<string, ButtonState>();

    /**
     * Set button to loading state
     * @param {string} buttonId - ID of the button element
     * @param {string} loadingText - Text to show during loading (optional)
     * @param {boolean} showSpinner - Whether to show spinner (default: true)
     * @returns {boolean} True if button was set to loading, false if already loading
     */
    setLoading(buttonId: string, loadingText: string | null = null, showSpinner = true) {
        const button = document.getElementById(buttonId) as HTMLButtonElement | null;
        if (!button) {
            console.warn(`Button with id "${buttonId}" not found`);
            return false;
        }

        // Check if already loading
        if (this.activeButtons.has(buttonId)) {
            return false; // Already in loading state
        }

        // Store original state
        const originalText = button.textContent;
        const originalDisabled = button.disabled;
        let spinnerId: string | null = null;

        // Disable button
        button.disabled = true;
        button.classList.add('button-loading');

        // Add spinner if requested
        if (showSpinner) {
            spinnerId = showButtonSpinner(buttonId);
        }

        // Update text if provided
        if (loadingText) {
            button.textContent = loadingText;
        }

        // Store state
        this.activeButtons.set(buttonId, {
            originalText,
            originalDisabled,
            spinnerId
        });

        return true;
    }

    /**
     * Restore button to normal state
     * @param {string} buttonId - ID of the button element
     */
    reset(buttonId: string) {
        const button = document.getElementById(buttonId) as HTMLButtonElement | null;
        if (!button) {
            return;
        }

        const state = this.activeButtons.get(buttonId);
        if (!state) {
            return; // Not in loading state
        }

        // Remove spinner if it exists
        if (state.spinnerId) {
            hideButtonSpinner(state.spinnerId);
        }

        // Restore original state
        button.disabled = state.originalDisabled;
        button.textContent = state.originalText;
        button.classList.remove('button-loading');

        // Remove from active buttons
        this.activeButtons.delete(buttonId);
    }

    /**
     * Check if button is in loading state
     * @param {string} buttonId - ID of the button element
     * @returns {boolean} True if button is loading
     */
    isLoading(buttonId: string) {
        return this.activeButtons.has(buttonId);
    }

    /**
     * Reset all buttons (useful for cleanup)
     */
    resetAll() {
        for (const buttonId of this.activeButtons.keys()) {
            this.reset(buttonId);
        }
    }
}

// Global button state manager instance
export const buttonStateManager = new ButtonStateManager();

/**
 * Show a loading spinner inside a button
 * @param {string} buttonId - ID of the button element
 * @returns {string} Spinner element ID
 */
function showButtonSpinner(buttonId: string): string | null {
    const button = document.getElementById(buttonId) as HTMLButtonElement | null;
    if (!button) return null;

    const spinnerId = `spinner-${buttonId}-${Date.now()}`;
    const spinner = document.createElement('span');
    spinner.id = spinnerId;
    spinner.className = 'button-spinner';
    spinner.innerHTML = '⟳';
    
    // Insert spinner at the beginning of button text
    button.insertBefore(spinner, button.firstChild);
    
    return spinnerId;
}

/**
 * Hide a button spinner
 * @param {string} spinnerId - ID of the spinner element
 */
function hideButtonSpinner(spinnerId: string) {
    const spinner = document.getElementById(spinnerId);
    if (spinner) {
        spinner.remove();
    }
}

/**
 * Show a full-page or container loading overlay
 * @param {string} containerId - ID of the container (optional, defaults to body)
 * @param {string} message - Loading message (optional)
 * @returns {string} Overlay element ID
 */
export function showLoadingOverlay(containerId: string | null = null, message: string | null = null): string | null {
    const container = containerId ? document.getElementById(containerId) : document.body;
    if (!container) {
        console.warn(`Container with id "${containerId}" not found`);
        return null;
    }

    const overlayId = `loading-overlay-${Date.now()}`;
    const overlay = document.createElement('div');
    overlay.id = overlayId;
    overlay.className = 'loading-overlay';
    
    const msg = message ?? t("game.loadingDefault");
    overlay.innerHTML = `
        <div class="loading-spinner-container">
            <div class="loading-spinner"></div>
            <div class="loading-message">${msg}</div>
        </div>
    `;
    
    container.classList.add("loading-overlay-parent");
    container.appendChild(overlay);
    
    return overlayId;
}

/**
 * Hide a loading overlay
 * @param {string} overlayId - ID of the overlay element
 */
export function hideLoadingOverlay(overlayId: string | null) {
    if (!overlayId) return;
    const overlay = document.getElementById(overlayId);
    if (overlay) {
        const parent = overlay.parentElement;
        overlay.remove();
        if (parent && !parent.querySelector(".loading-overlay")) {
            parent.classList.remove("loading-overlay-parent");
        }
    }
}

/**
 * Show a progress indicator
 * @param {string} containerId - ID of the container to show progress in
 * @param {number} percentage - Progress percentage (0-100)
 * @param {string} message - Progress message (optional)
 * @returns {string} Progress element ID
 */
export function showProgress(containerId: string, percentage: number, message: string | null = null) {
    const container = document.getElementById(containerId);
    if (!container) {
        console.warn(`Container with id "${containerId}" not found`);
        return null;
    }

    let progressEl = document.getElementById(`${containerId}-progress`);
    if (!progressEl) {
        progressEl = document.createElement('div');
        progressEl.id = `${containerId}-progress`;
        progressEl.className = 'progress-indicator';
        progressEl.innerHTML = `
            <div class="progress-bar">
                <div class="progress-bar-fill"></div>
            </div>
            <div class="progress-message"></div>
        `;
        container.appendChild(progressEl);
    }

    const progressBarFill = progressEl.querySelector<HTMLElement>('.progress-bar-fill');
    const progressMessage = progressEl.querySelector('.progress-message');
    
    if (progressBarFill) {
        progressBarFill.style.setProperty("--progress-pct", `${Math.min(100, Math.max(0, percentage))}%`);
    }
    
    if (progressMessage && message) {
        progressMessage.textContent = message;
    }

    progressEl.classList.remove('hidden');
    
    return `${containerId}-progress`;
}

/**
 * Hide a progress indicator
 * @param {string} containerId - ID of the container
 */
export function hideProgress(containerId: string) {
    const progressEl = document.getElementById(`${containerId}-progress`);
    if (progressEl) {
        progressEl.classList.add('hidden');
    }
}

/**
 * Wrapper function to execute async operation with loading state
 * @param {string} buttonId - ID of the button to show loading state on
 * @param {Function} asyncFn - Async function to execute
 * @param {string} loadingText - Text to show during loading (optional)
 * @returns {Promise} Promise from the async function
 */
export async function withLoading<T>(buttonId: string, asyncFn: () => T | Promise<T>, loadingText: string | null = null): Promise<T | undefined> {
    // Set button to loading state
    const wasSet = buttonStateManager.setLoading(buttonId, loadingText, true);
    if (!wasSet) {
        console.warn(`Button "${buttonId}" is already in loading state, skipping operation`);
        return;
    }

    try {
        const result = await asyncFn();
        return result;
    } finally {
        // Always reset button state
        buttonStateManager.reset(buttonId);
    }
}

/**
 * Prevent double-submission by checking if operation is already in progress
 * @param {string} operationId - Unique identifier for the operation
 * @param {Function} asyncFn - Async function to execute
 * @returns {Promise} Promise from the async function
 */
const activeOperations = new Set<string>();

export async function preventDoubleSubmission<T>(operationId: string, asyncFn: () => T | Promise<T>): Promise<T | undefined> {
    if (activeOperations.has(operationId)) {
        console.warn(`Operation "${operationId}" is already in progress`);
        return;
    }

    activeOperations.add(operationId);

    try {
        const result = await asyncFn();
        return result;
    } finally {
        activeOperations.delete(operationId);
    }
}

