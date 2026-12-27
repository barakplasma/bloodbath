<%# page.js and map.js fill this in. %>
<%
const ui = require('ui')
ctx.req.event.get('superdash').allowMap() // OpenStreetMap's pictures, which the page's security policy blocks otherwise
-%>
<link rel="stylesheet" href="<%= asset('/collections/leaflet-1.9.4/leaflet.css') %>">
<link rel="stylesheet" href="<%= asset('/fleet-map/map.css') %>">
<div role="alert" data-problem hidden></div>

<div class="fleet-map">
  <div class="fleet-view">
    <div class="fleet-tiles" data-fleet></div>
    <canvas class="fleet-shots" data-shots></canvas>
    <div class="fleet-legend" data-legend>Loading the edges…</div>
  </div>
  <aside class="fleet-side" aria-label="Edge" data-edge inert>
    <div class="fleet-edge">
      <div class="fleet-edge-head">
        <div><h2 data-text="name"></h2><span data-text="region"></span></div>
        <span data-status="online"><%- ui.badge('online', 'ok') %></span>
        <span data-status="draining"><%- ui.badge('draining', 'warn') %></span>
        <span data-status="late"><%- ui.badge('late', 'warn') %></span>
        <span data-status="offline"><%- ui.badge('offline', 'bad') %></span>
        <%- ui.button({ icon: 'x', title: 'Close', small: true, type: 'button', 'data-close': true }) %>
      </div>
      <p><small data-text="seen"></small></p>
      <h3>Requests <span data-text="window"></span></h3>
      <p class="fleet-traffic"><strong data-text="requests"></strong> <strong data-text="errors"></strong></p>
      <span class="fleet-spark" data-spark></span>
      <h3>Where the visitors are</h3>
      <div class="fleet-tiles fleet-heat" data-heat></div>
      <p class="fleet-countries" data-countries></p>
      <h3>Busiest hosts</h3>
      <%- ui.table({ columns: ['Host', { label: 'Requests', numeric: true }], rows: [], body: { 'data-rows': 'hosts' } }) %>
      <h3>Busiest IP addresses</h3>
      <%- ui.table({ columns: ['IP address', { label: 'Requests', numeric: true }], rows: [], body: { 'data-rows': 'ips' } }) %>
    </div>
  </aside>
</div>
<p><small>Each dot is an edge. A moving point is a live request: pale blue on its way to the edge that serves it, then green on its way back, or yellow for a 4xx answer and red for a 5xx. A ring is a request that the edge served itself.</small></p>

<script src="<%= asset('/collections/leaflet-1.9.4/leaflet.js') %>" defer></script>
<script src="<%= asset('/fleet-map/map.js') %>" defer></script>
<script src="<%= asset('/fleet-map/page.js') %>" defer></script>
