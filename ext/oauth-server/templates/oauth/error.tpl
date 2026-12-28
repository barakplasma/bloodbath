{{template "head" .}}
<h1>Something's wrong</h1><p class="err">{{.Error}}</p>{{if .ReturnURL}}<p class="msg"><a href="{{.ReturnURL}}">Go to {{.ClientHost}}</a></p>{{end}}{{template "foot" .}}
