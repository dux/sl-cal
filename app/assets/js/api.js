// Api(name, params) posts JSON to the lux-go API, /api/<name>, and resolves with the answer's data.
// A failure toasts its message and rejects with the answer's error ({code, message, fields}).
//   const task = await Api('task/update', { ref, name })

window.Api = async (name, params = {}) => {
  const res = await Fez.req({ method: 'POST', url: '/api/' + name, data: params, json: true })
  const body = res.data && typeof res.data == 'object'
    ? res.data
    : { ok: false, error: { message: res.status ? `Server error (${res.status})` : 'Network error - request not sent' } }
  if (body.ok) return body.data
  Toast.api(body)
  throw body.error
}
