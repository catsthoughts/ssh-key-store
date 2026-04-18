import { HttpErrorResponse } from '@angular/common/http';

const STATUS_MESSAGES: Record<number, string> = {
  0:   'No connection to server. Check your network.',
  401: 'Session expired. Please log in again.',
  403: 'You do not have permission to perform this action.',
  404: 'Resource not found.',
  409: 'Conflict: record already exists.',
  422: 'Validation failed.',
  429: 'Too many requests. Please try again later.',
  500: 'Internal server error. Please try again later.',
  502: 'Server unavailable (502). Please try again later.',
  503: 'Service temporarily unavailable. Please try again later.',
};

/**
 * Extracts a human-readable error message from an Angular HttpErrorResponse.
 * Priority: server JSON `error` field → status-based fallback → generic.
 */
export function extractErrorMessage(err: unknown): string {
  if (!(err instanceof HttpErrorResponse)) {
    return 'Unknown error.';
  }

  // Server returned a JSON body with an `error` field — use it directly
  const serverMsg: string | undefined = err.error?.error;
  if (serverMsg && typeof serverMsg === 'string') {
    return serverMsg;
  }

  // Status-based fallback
  const statusMsg = STATUS_MESSAGES[err.status];
  if (statusMsg) {
    return statusMsg;
  }

  // Last resort
  return `Error ${err.status}: ${err.statusText || 'unknown error'}`;
}
