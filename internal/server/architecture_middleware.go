package server

import (
	"encoding/json"
	"sort"

	"github.com/graphvein/graphvein/internal/contract"
)

// middlewareItem is one middleware, layer or security scheme that runs
// before the routes of a link: its name, the path it is mounted at (empty
// at / and for the route's own), how many of the link's calls reach a route
// it runs before, and how often one route lists it when more than once.
// Login is true only when the source declares a security scheme or a login
// library, never from the name.
type middlewareItem struct {
	Name  string `json:"name"`
	At    string `json:"at,omitempty"`
	Login bool   `json:"login"`
	Calls int    `json:"calls"`
	Times int    `json:"times,omitempty"`
}

// cellMiddleware is the auth cell of an HTTP link as a list (T145).
// Unread counts the distinct places the reader could not follow, Earlier
// the most route layers registered before one of the routes (they act as
// middleware when they call next()). None and Unknown count the calls
// whose route lists nothing, or for which nothing is stored.
type cellMiddleware struct {
	Items      []middlewareItem `json:"items"`
	Calls      int              `json:"calls"`
	None       int              `json:"none"`
	Unknown    int              `json:"unknown"`
	Unread     int              `json:"unread"`
	Earlier    int              `json:"earlier"`
	Documented []string         `json:"documented"`
}

// routeMiddleware is what one call's route contributes to the list.
type routeMiddleware struct {
	items      []middlewareItem
	unread     []string
	earlier    int
	listed     bool
	documented []string
}

func (r *routeMiddleware) add(name, at string, login bool) {
	if at == "/" {
		at = ""
	}
	for i := range r.items {
		if r.items[i].Name == name && r.items[i].At == at {
			r.items[i].Times++
			r.items[i].Login = r.items[i].Login || login
			return
		}
	}
	r.items = append(r.items, middlewareItem{Name: name, At: at, Login: login, Times: 1})
}

func (r *routeMiddleware) addUnread(entries []map[string]any) {
	for _, u := range entries {
		reason, _ := u["reason"].(string)
		if earlierRouteReason(reason) {
			r.earlier++
			continue
		}
		key, err := json.Marshal(u)
		if err != nil {
			key = []byte(reason)
		}
		r.unread = append(r.unread, string(key))
	}
}

// middlewareOf reads the attributes routeAuth words (AA1 to AA6).
func middlewareOf(route contract.Node, ok bool, documented [][]string, call contract.Node, callOK bool) routeMiddleware {
	var r routeMiddleware
	framework, _ := route.Attributes["framework"].(string)
	if ok {
		switch framework {
		case "fastapi":
			for _, s := range objects(route.Attributes["security_dependencies"]) {
				if class, _ := s["class"].(string); class != "" {
					r.add(class, "", true)
				}
			}
			r.addUnread(objects(route.Attributes["security_dependencies_unknown"]))
		case "express":
			if list, isList := route.Attributes["middleware"].([]any); isList {
				r.listed = true
				declared := map[string]bool{}
				for _, d := range objects(route.Attributes["middleware_declares"]) {
					if name, _ := d["name"].(string); name != "" {
						declared[name] = true
					}
				}
				for _, code := range stringList(list) {
					r.add(middlewareName(code), "", declared[code])
				}
			}
			for _, m := range objects(route.Attributes["mounted_middleware"]) {
				name, _ := m["name"].(string)
				prefix, _ := m["prefix"].(string)
				_, login := m["declares"].(map[string]any)
				r.add(middlewareName(name), prefix, login)
			}
			r.addUnread(objects(route.Attributes["mounted_middleware_unknown"]))
		case "axum":
			layer := func(l map[string]any) {
				expression, _ := l["expression"].(string)
				_, login := l["declares"].(map[string]any)
				r.add(expression, "", login)
			}
			for _, l := range objects(route.Attributes["layers"]) {
				if stack := objects(l["stack"]); len(stack) > 0 {
					for _, s := range stack {
						layer(s)
					}
				} else {
					layer(l)
				}
			}
			r.addUnread(objects(route.Attributes["layers_unknown"]))
		}
	}
	for _, names := range documented {
		if len(names) == 0 {
			r.documented = append(r.documented, "none")
		} else {
			r.documented = append(r.documented, names...)
		}
	}
	if callOK {
		r.documented = append(r.documented, clientSecurity(call)...)
	}
	return r
}

// mergeMiddleware is the list of a link: declared logins first, then the
// middleware that runs before the most calls, in the order as written.
func mergeMiddleware(routes []routeMiddleware) *cellMiddleware {
	out := &cellMiddleware{Items: []middlewareItem{}, Documented: []string{}, Calls: len(routes)}
	type key struct{ name, at string }
	at := map[key]int{}
	unread := map[string]bool{}
	for _, r := range routes {
		for _, u := range r.unread {
			unread[u] = true
		}
		out.Earlier = max(out.Earlier, r.earlier)
		out.Documented = append(out.Documented, r.documented...)
		if len(r.items) == 0 && len(r.unread) == 0 && r.earlier == 0 && len(r.documented) == 0 {
			if r.listed {
				out.None++
			} else {
				out.Unknown++
			}
		}
		for _, item := range r.items {
			k := key{item.Name, item.At}
			i, seen := at[k]
			if !seen {
				i = len(out.Items)
				at[k] = i
				out.Items = append(out.Items, middlewareItem{Name: item.Name, At: item.At})
			}
			held := &out.Items[i]
			held.Calls++
			held.Login = held.Login || item.Login
			held.Times = max(held.Times, item.Times)
		}
	}
	for i := range out.Items {
		if out.Items[i].Times == 1 {
			out.Items[i].Times = 0
		}
	}
	out.Unread = len(unread)
	out.Documented = distinct(out.Documented)
	sort.SliceStable(out.Items, func(i, j int) bool {
		a, b := out.Items[i], out.Items[j]
		if a.Login != b.Login {
			return a.Login
		}
		return a.Calls > b.Calls
	})
	return out
}
