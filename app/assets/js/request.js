// Headers for every same-origin Fez.req (Api, api-form, ui-dialog, pjax): the CSRF token of the
// layout's meta tag, read per request.

const csrf = () => document.querySelector('meta[name="csrf-token"]')?.content

Object.defineProperty(Fez.req.headers, 'x-csrf-token', { get: csrf, enumerable: true })
