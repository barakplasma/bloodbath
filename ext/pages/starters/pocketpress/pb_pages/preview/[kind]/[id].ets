<%
const { dateOf, longDate } = require(__hooks + '/pocketpress/site')
const record = data.record as core.Record
const status = record.getString('status')
const date = data.kind === 'posts' ? record.getString('published_at') : ''
const state = status === 'draft' ? 'Draft' : status === 'review' ? 'In review'
  : date && dateOf(date) > new Date() ? `Scheduled for ${longDate(date)}` : 'Published'
slot('bar', () => { %><aside class="preview-bar" aria-label="Preview"><strong>Preview</strong> <span><%= state %></span></aside><% })
-%>
<%- data.kind === 'posts' ? include('post', { post: record }) : include('page', { page: record }) %>
