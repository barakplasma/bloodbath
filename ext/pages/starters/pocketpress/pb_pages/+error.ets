<%
const { status, message } = ctx.error!
const missing = status === 404
const heading = missing ? 'Page not found' : 'Something went wrong'
meta('title', heading)
// httpError(404) with no message says "Not Found", which the heading already does.
const text = missing && message !== 'Not Found' ? message
  : missing ? 'Nothing is at this address. It may have moved or been taken down.' : 'The page couldn’t be shown. Try again in a moment.'
-%>
<%- include('problem', { status, heading, message: text }) %>
