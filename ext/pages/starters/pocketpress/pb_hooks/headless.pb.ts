/// <reference path="../types.d.ts" />

// The site without its dashboard: posts and pages as Markdown through the record API, whose rules and hooks decide as
// always, and two addresses of the kit's own. mcp.pb.ts has the tools for agents over them.
import { can } from './pocketpress/can'
import { homePage } from './pocketpress/site'
import { addViews, checkDelete, readMarkdown, saveMenu, saveUnchanged, siteInfo } from './pocketpress/headless'

// { "markdown": "..." } instead of a body
onRecordCreateRequest((e) => (readMarkdown(e), e.next()), 'posts', 'pages')
onRecordUpdateRequest((e) => (readMarkdown(e), saveUnchanged(e)), 'posts', 'pages')

onRecordDeleteRequest((e) => (checkDelete(e), saveUnchanged(e, { if_updated: e.requestInfo().query.if_updated })), 'posts', 'pages', 'media')

// ?with=markdown,html,author,preview
onRecordsListRequest((e) => (addViews(e, e.records as core.Record[]), e.next()), 'posts', 'pages')
onRecordViewRequest((e) => (addViews(e, [e.record!]), e.next()), 'posts', 'pages')

// A home page that isn't published has the blog in its place on the site, and here for those who can't edit pages.
onRecordEnrich((e) => {
  if (e.record!.getString('home') && !can(e.requestInfo?.auth, 'pages') && !homePage(e.app)) e.record!.set('home', '')
  return e.next()
}, 'site')

routerAdd('GET', '/api/pocketpress/site', (e) => e.json(200, siteInfo(e)))
routerAdd('PUT', '/api/pocketpress/menu', (e) => e.json(200, saveMenu(e)), $apis.requireAuth())
