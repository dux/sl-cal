import PostWind from 'postwind'

// Shortcuts are the app's few named styles; everything else is PostWind utility classes in place.
// A shortcut never overrides a property another one it names sets (their order is not defined),
// so every button builds on the colorless btn-base, and a size change is utilities on the element.
PostWind.init({
  body: true,
  shortcuts: {
    page: 'w-full px-4 d:px-6',
    'btn-base': 'inline-flex items-center justify-center gap-1.5 whitespace-nowrap rounded-md border px-3 py-1.5 text-sm font-medium transition-colors cursor-pointer disabled:opacity-50 disabled:cursor-wait',
    btn: 'btn-base border-stone-300 bg-white text-stone-700 shadow-xs hover:bg-stone-50',
    'btn-primary': 'btn-base border-indigo-600 bg-indigo-600 text-white shadow-xs hover:border-indigo-500 hover:bg-indigo-500',
    'btn-ghost': 'btn-base border-transparent bg-transparent text-stone-700 hover:bg-stone-100',
    'btn-danger': 'btn-base border-red-200 bg-white text-red-700 shadow-xs hover:bg-red-50',
    field: 'block w-full rounded-md border border-stone-300 bg-white px-3 py-2 text-sm text-stone-900 placeholder:text-stone-400 focus:border-indigo-500 focus:outline-none focus:ring-3 focus:ring-indigo-500/15',
    'field-label': 'mb-1 block text-sm font-medium text-stone-600',
    badge: 'inline-flex items-center gap-1 whitespace-nowrap rounded-md border px-2 py-0.5 text-sm font-medium',
    // api-form's box and its field error bubble
    form: 'block rounded-lg border border-stone-200 bg-white p-5',
    'error-message': 'block rounded-b-md border border-t-0 border-red-200 bg-red-50 px-2.5 py-1 text-sm text-red-800 cursor-pointer',
  },
})
