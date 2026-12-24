// State observers module
// Provides convenient hooks and utilities for observing state changes

import { stateManager, type StateChangeListener } from './state';
import { log } from './utils';

type ElementOrSelector = Element | string | null;
type Values = Record<string, unknown>;

/**
 * Creates a state observer that automatically updates a DOM element
 * @param {string} path - State path to observe
 * @param {Function} transform - Function to transform state value to display value
 * @param {HTMLElement|string} element - DOM element or selector
 * @returns {number} Listener ID for cleanup
 */
export function observeState(path: string, transform: ((value: unknown) => string) | null, element: ElementOrSelector): number | null {
    const el = typeof element === 'string' ? document.querySelector(element) : element;
    if (!el) {
        log(`⚠️ Element not found for state observer: ${element}`);
        return null;
    }
    
    // Initial update
    const initialValue = stateManager.get(path);
    el.textContent = transform ? transform(initialValue) : String(initialValue ?? "");
    
    // Subscribe to changes
    return stateManager.subscribe(path, (newValue) => {
        el.textContent = transform ? transform(newValue) : String(newValue ?? "");
    });
}

/**
 * Creates a state observer that updates element visibility based on state
 * @param {string} path - State path to observe
 * @param {Function} condition - Function that returns true to show, false to hide
 * @param {HTMLElement|string} element - DOM element or selector
 * @returns {number} Listener ID for cleanup
 */
export function observeVisibility(path: string, condition: (value: unknown) => boolean, element: ElementOrSelector): number | null {
    const el = typeof element === 'string' ? document.querySelector(element) : element;
    if (!el) {
        log(`⚠️ Element not found for visibility observer: ${element}`);
        return null;
    }
    
    // Initial update
    const initialValue = stateManager.get(path);
    if (condition(initialValue)) {
        el.classList.remove('hidden');
    } else {
        el.classList.add('hidden');
    }
    
    // Subscribe to changes
    return stateManager.subscribe(path, (newValue) => {
        if (condition(newValue)) {
            el.classList.remove('hidden');
        } else {
            el.classList.add('hidden');
        }
    });
}

/**
 * Creates a state observer that updates element class based on state
 * @param {string} path - State path to observe
 * @param {Function} getClass - Function that returns class name(s) based on state value
 * @param {HTMLElement|string} element - DOM element or selector
 * @returns {number} Listener ID for cleanup
 */
export function observeClass(path: string, getClass: (value: unknown) => string | null, element: ElementOrSelector): number | null {
    const el = typeof element === 'string' ? document.querySelector(element) : element;
    if (!el) {
        log(`⚠️ Element not found for class observer: ${element}`);
        return null;
    }
    
    // Initial update
    const initialValue = stateManager.get(path);
    const className = getClass(initialValue);
    if (className) {
        el.className = className;
    }
    
    // Subscribe to changes
    return stateManager.subscribe(path, (newValue) => {
        const className = getClass(newValue);
        if (className) {
            el.className = className;
        }
    });
}

/**
 * Creates a state observer that calls a callback when state changes
 * @param {string} path - State path to observe
 * @param {Function} callback - Callback function
 * @param {boolean} immediate - Whether to call callback immediately with current value
 * @returns {number} Listener ID for cleanup
 */
export function observe(path: string, callback: StateChangeListener, immediate = false): number {
    if (immediate) {
        const currentValue = stateManager.get(path);
        callback(currentValue, currentValue, path);
    }
    
    return stateManager.subscribe(path, callback);
}

/**
 * Creates a state observer that watches multiple paths
 * @param {Array<string>} paths - Array of state paths to observe
 * @param {Function} callback - Callback function that receives values object
 * @param {boolean} immediate - Whether to call callback immediately
 * @returns {Array<number>} Array of listener IDs for cleanup
 */
export function observeMultiple(paths: string[], callback: (values: Values) => void, immediate = false): number[] {
    const values: Values = {};
    const listenerIds: number[] = [];
    
    // Get initial values
    paths.forEach(path => {
        values[path] = stateManager.get(path);
    });
    
    if (immediate) {
        callback(values);
    }
    
    // Subscribe to each path
    paths.forEach(path => {
        const id = stateManager.subscribe(path, (newValue) => {
            values[path] = newValue;
            callback(values);
        });
        listenerIds.push(id);
    });
    
    return listenerIds;
}

/**
 * Creates a state observer that debounces updates
 * @param {string} path - State path to observe
 * @param {Function} callback - Callback function
 * @param {number} delay - Debounce delay in milliseconds
 * @returns {number} Listener ID for cleanup
 */
export function observeDebounced(path: string, callback: StateChangeListener, delay = 300): number {
    let timeoutId: ReturnType<typeof setTimeout> | null = null;
    
    return stateManager.subscribe(path, (newValue, oldValue, path) => {
        if (timeoutId) {
            clearTimeout(timeoutId);
        }
        timeoutId = setTimeout(() => {
            callback(newValue, oldValue, path);
        }, delay);
    });
}

/**
 * Cleanup utility to unsubscribe multiple listeners
 * @param {number|Array<number>} listenerIds - Single listener ID or array of IDs
 */
export function cleanup(listenerIds: number | null | (number | null)[]) {
    const ids = Array.isArray(listenerIds) ? listenerIds : [listenerIds];
    ids.forEach(id => {
        if (id !== null && id !== undefined) {
            stateManager.unsubscribe(id);
        }
    });
}

/**
 * Creates a state observer manager for a component
 * Useful for managing multiple observers and cleaning them up together
 */
export class ObserverManager {
    private listeners: number[] = [];
    
    /**
     * Add an observer
     * @param {number} listenerId - Listener ID from subscribe/observe
     */
    add(listenerId: number | null) {
        if (listenerId !== null && listenerId !== undefined) {
            this.listeners.push(listenerId);
        }
    }
    
    /**
     * Observe state with automatic cleanup
     * @param {string} path - State path
     * @param {Function} callback - Callback function
     * @param {boolean} immediate - Call immediately
     * @returns {number} Listener ID
     */
    observe(path: string, callback: StateChangeListener, immediate = false): number {
        const id = observe(path, callback, immediate);
        this.add(id);
        return id;
    }
    
    /**
     * Cleanup all observers
     */
    cleanup() {
        cleanup(this.listeners);
        this.listeners = [];
    }
}

