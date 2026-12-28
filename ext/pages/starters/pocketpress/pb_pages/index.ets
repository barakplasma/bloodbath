<%- data.page ? include('page', { page: data.page }) : include('blog', { site: data.site, list: data.list, atHome: true }) %>
