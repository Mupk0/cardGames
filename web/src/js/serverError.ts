// Errors sent by the server over HTTP and WebSocket

import { hasMessage, t } from "../i18n/i18n";

/** Codes are listed in internal/apperr/codes.go. `message` is in English and is meant for developers. */
export interface ServerError {
    code?: string;
    message?: string;
    params?: Record<string, string | number>;
}

/** Text of a server error in the current language. */
export function serverErrorText(error: ServerError): string {
    const key = `serverError.${error.code}`;
    if (hasMessage(key)) {
        return t(key, error.params);
    }
    // The server is newer than the client
    return error.message || t("error.unexpected");
}
