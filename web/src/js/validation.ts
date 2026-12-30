// Form validation module
// Provides real-time input validation with inline error messages

import { t } from "../i18n/i18n";
import { inputValue } from "./dom";

export interface PasswordStrength {
    level: number;
    label: string;
    percentage: number;
}

/**
 * Validates username
 * @param {string} username - Username to validate
 * @returns {object} Validation result with isValid and message
 */
export function validateUsername(username: string) {
    const trimmed = username.trim();
    
    if (!trimmed) {
        return { isValid: false, message: t("validation.usernameRequired") };
    }
    
    if (trimmed.length < 3) {
        return { isValid: false, message: t("validation.usernameMin") };
    }
    
    if (trimmed.length > 20) {
        return { isValid: false, message: t("validation.usernameMax") };
    }
    
    // Allow alphanumeric, underscore, and hyphen
    const usernameRegex = /^[a-zA-Z0-9_-]+$/;
    if (!usernameRegex.test(trimmed)) {
        return { isValid: false, message: t("validation.usernameChars") };
    }
    
    return { isValid: true, message: '' };
}

/** The same as emailRegex in internal/util/validation.go. */
const EMAIL = /^[a-zA-Z0-9.!#$%&'*+/=?^_`{|}~-]+@[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)+$/;

export function validateEmail(email: string) {
    const trimmed = email.trim();
    if (!trimmed) {
        return { isValid: false, message: t("validation.emailRequired") };
    }
    if (trimmed.length > 254 || !EMAIL.test(trimmed)) {
        return { isValid: false, message: t("validation.emailInvalid") };
    }
    return { isValid: true, message: '' };
}

/**
 * Validates password and calculates strength
 * @param {string} password - Password to validate
 * @returns {object} Validation result with isValid, message, and strength
 */
export function validatePassword(password: string) {
    if (!password) {
        return { 
            isValid: false, 
            message: t("validation.passwordRequired"),
            strength: { level: 0, label: "", percentage: 0 }
        };
    }
    
    if (password.length < 8) {
        return { 
            isValid: false, 
            message: t("validation.passwordMin"),
            strength: { level: 0, label: t("password.strength.tooShort"), percentage: 0 }
        };
    }
    
    // Calculate password strength
    const strength = calculatePasswordStrength(password);
    
    return { 
        isValid: true, 
        message: '',
        strength: strength
    };
}

/**
 * Validates the password on the login form. The length is not checked: accounts created before the
 * minimum was raised may have shorter passwords.
 * @param {string} password - Password to validate
 * @returns {object} Validation result with isValid and message
 */
export function validateLoginPassword(password: string) {
    return password
        ? { isValid: true, message: '' }
        : { isValid: false, message: t("validation.passwordRequired") };
}

/**
 * Calculates password strength based on various criteria
 * @param {string} password - Password to analyze
 * @returns {object} Strength object with level, label, and percentage
 */
function calculatePasswordStrength(password: string) {
    let score = 0;
    const checks = {
        length: password.length >= 8,
        lowercase: /[a-z]/.test(password),
        uppercase: /[A-Z]/.test(password),
        numbers: /[0-9]/.test(password),
        special: /[^a-zA-Z0-9]/.test(password)
    };
    
    // Length scoring
    if (password.length >= 8) score += 1;
    if (password.length >= 12) score += 1;
    if (password.length >= 16) score += 1;
    
    // Character type scoring
    if (checks.lowercase) score += 1;
    if (checks.uppercase) score += 1;
    if (checks.numbers) score += 1;
    if (checks.special) score += 1;
    
    // Determine strength level (0-4)
    let level, label, percentage;
    if (score <= 2) {
        level = 1;
        label = t("password.strength.weak");
        percentage = 25;
    } else if (score <= 4) {
        level = 2;
        label = t("password.strength.fair");
        percentage = 50;
    } else if (score <= 6) {
        level = 3;
        label = t("password.strength.good");
        percentage = 75;
    } else {
        level = 4;
        label = t("password.strength.strong");
        percentage = 100;
    }
    
    return { level, label, percentage, checks };
}

/**
 * Shows inline error message for a field
 * @param {string} fieldId - ID of the input field
 * @param {string} message - Error message to display
 */
export function showFieldError(fieldId: string, message: string) {
    const field = document.getElementById(fieldId);
    if (!field) return;
    
    // Remove existing error class
    field.classList.remove('input-error');
    field.classList.add('input-valid');
    
    // Find or create error message element
    let errorEl = document.getElementById(`${fieldId}Error`);
    if (!errorEl) {
        errorEl = document.createElement('div');
        errorEl.id = `${fieldId}Error`;
        errorEl.className = 'field-error';
        field.parentNode?.appendChild(errorEl);
    }
    
    if (message) {
        field.classList.remove('input-valid');
        field.classList.add('input-error');
        errorEl.textContent = message;
        errorEl.classList.remove('hidden');
    } else {
        field.classList.remove('input-error');
        field.classList.add('input-valid');
        errorEl.classList.add('hidden');
    }
}

/**
 * Updates password strength indicator
 * @param {string} fieldId - ID of the password input field
 * @param {object} strength - Strength object from validatePassword
 */
export function updatePasswordStrength(fieldId: string, strength: PasswordStrength | null) {
    const strengthContainer = document.getElementById(`${fieldId}Strength`);
    if (!strengthContainer) return;
    
    if (!strength || strength.level === 0) {
        strengthContainer.classList.add('hidden');
        return;
    }
    
    strengthContainer.classList.remove('hidden');
    
    // Update strength bar
    const strengthBar = strengthContainer.querySelector<HTMLElement>('.strength-bar-fill');
    if (strengthBar) {
        strengthBar.style.setProperty("--strength-pct", `${strength.percentage}%`);
        strengthBar.className = `strength-bar-fill strength-${strength.level}`;
    }
    
    // Update strength label
    const strengthLabel = strengthContainer.querySelector('.strength-label');
    if (strengthLabel) {
        strengthLabel.textContent = strength.label;
        strengthLabel.className = `strength-label strength-${strength.level}`;
    }
}

/**
 * Debounce function to limit function calls
 * @param {Function} func - Function to debounce
 * @param {number} wait - Wait time in milliseconds
 * @returns {Function} Debounced function
 */
export function debounce<A extends unknown[]>(func: (...args: A) => void, wait: number): (...args: A) => void {
    let timeout: ReturnType<typeof setTimeout> | undefined;
    return function executedFunction(...args: A) {
        const later = () => {
            clearTimeout(timeout);
            func(...args);
        };
        clearTimeout(timeout);
        timeout = setTimeout(later, wait);
    };
}

/**
 * Validates login form
 * @returns {object} Validation result with isValid and errors
 */
export function validateLoginForm() {
    const username = inputValue("loginUsername").trim();
    const password = inputValue("loginPassword");
    
    const usernameValidation = validateUsername(username);
    const passwordValidation = validateLoginPassword(password);
    
    showFieldError('loginUsername', usernameValidation.message);
    showFieldError('loginPassword', passwordValidation.message);
    
    return {
        isValid: usernameValidation.isValid && passwordValidation.isValid,
        errors: {
            username: usernameValidation.message,
            password: passwordValidation.message
        }
    };
}

/** Validates a field where the player chooses a password, and shows how strong it is. */
export function validateNewPassword(fieldId: string) {
    const validation = validatePassword(inputValue(fieldId));
    showFieldError(fieldId, validation.message);
    updatePasswordStrength(fieldId, validation.strength);
    return validation;
}

/**
 * Validates register form
 * @param {string} prefix - Beginning of the ids of its fields
 * @returns {object} Validation result with isValid and errors
 */
export function validateRegisterForm(prefix: "reg" | "upgrade" = "reg") {
    const usernameValidation = validateUsername(inputValue(`${prefix}Username`));
    const emailValidation = validateEmail(inputValue(`${prefix}Email`));
    const passwordValidation = validateNewPassword(`${prefix}Password`);
    
    showFieldError(`${prefix}Username`, usernameValidation.message);
    showFieldError(`${prefix}Email`, emailValidation.message);
    
    return {
        isValid: usernameValidation.isValid && emailValidation.isValid && passwordValidation.isValid,
        errors: {
            username: usernameValidation.message,
            email: emailValidation.message,
            password: passwordValidation.message
        }
    };
}

/**
 * Clears all validation errors and indicators
 */
export function clearValidationErrors() {
    const errorElements = document.querySelectorAll('.field-error');
    errorElements.forEach(el => el.classList.add('hidden'));
    
    const inputFields = document.querySelectorAll('.input-error, .input-valid');
    inputFields.forEach(field => {
        field.classList.remove('input-error', 'input-valid');
    });
    
    const strengthIndicators = document.querySelectorAll('.password-strength');
    strengthIndicators.forEach(indicator => indicator.classList.add('hidden'));
}

