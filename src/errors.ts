/**
 * Typed error classes for the URL Shortener service.
 * Each class carries a statusCode used by the API layer to
 * map the error to the correct HTTP response.
 */

export class ValidationError extends Error {
  readonly statusCode = 422;

  constructor(message: string) {
    super(message);
    this.name = 'ValidationError';
  }
}

export class ConflictError extends Error {
  readonly statusCode = 409;

  constructor(message: string) {
    super(message);
    this.name = 'ConflictError';
  }
}

export class NotFoundError extends Error {
  readonly statusCode = 404;

  constructor(message: string) {
    super(message);
    this.name = 'NotFoundError';
  }
}

export class StorageError extends Error {
  readonly statusCode = 500;

  constructor(message: string) {
    super(message);
    this.name = 'StorageError';
  }
}
