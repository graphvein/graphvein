package identity

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/gateway"
)

// oracleScripts are entrypoint scripts of our own; each run starts from
// the same files, with the environment and the /tmp files of its rounds.
var oracleScripts = map[string]string{
	"render":              `envsubst '${SHOP_HOST}' < /etc/nginx/conf.d/default.conf.template > /etc/nginx/conf.d/default.conf`,
	"render all":          `envsubst < /etc/nginx/conf.d/default.conf.template > /etc/nginx/conf.d/default.conf`,
	"list without braces": `envsubst '$SHOP_HOST:$OTHER' < /etc/nginx/conf.d/default.conf.template > /etc/nginx/conf.d/default.conf`,
	"list names another":  `envsubst '${OTHER}' < /etc/nginx/conf.d/default.conf.template > /etc/nginx/conf.d/default.conf`,
	"delete lines": `cp /etc/nginx/conf.d/default.conf.template /etc/nginx/conf.d/default.conf
sed -i '1,2d' /etc/nginx/conf.d/default.conf`,
	"delete one line, a range that ends before it": `cp /etc/nginx/conf.d/default.conf.template /etc/nginx/conf.d/default.conf
sed -i '2d' /etc/nginx/conf.d/default.conf
sed -i '1,1d' /etc/nginx/conf.d/default.conf`,
	"pages": `BASE=/usr/share/nginx/html
if [ -n "$KEY" ]; then
  sed -i "s|a|$KEY|g" $BASE/on.html
  cp $BASE/on.html $BASE/state.html
else
  cp "$BASE/off.html" ${BASE}/state.html
fi
chmod 644 $BASE/state.html; mkdir -p /tmp/more`,
	"both ways": `envsubst '${SHOP_HOST}' < /etc/nginx/conf.d/default.conf.template > /etc/nginx/conf.d/default.conf
if [ -f /tmp/module.so -a -n "$KEY" ]
then
  mv /tmp/module.so /usr/lib/nginx/modules
  cat - /etc/nginx/nginx.conf << !END! > /tmp/nginx.conf
# added
load_module modules/module.so;

env NAME;
!END!
  mv /tmp/nginx.conf /etc/nginx/nginx.conf
  echo "{}" > /tmp/state.json
else
  echo "off"
  sed -i '1,2d' /etc/nginx/conf.d/default.conf
fi`,
	"nested, elif and guards": `cp /etc/nginx/conf.d/default.conf.template /etc/nginx/conf.d/default.conf
result=$(echo "$KEY" 2>&1 | grep "k")
if [ -n "$result" ]; then
  [[ "${KEY}" != */ ]] && KEY="${KEY}/"
  if [ -f /tmp/module.so ]; then echo x > /usr/share/nginx/html/x.html; fi
elif [ -f /tmp/module.so ]; then
  sed -i '1d' /etc/nginx/conf.d/default.conf
fi`,
	"arguments": `if [ -n "$1" ]
then
    exec "$@"
fi
cp /etc/nginx/conf.d/default.conf.template /etc/nginx/conf.d/default.conf`,
	"argument without quotes": `cp /etc/nginx/conf.d/default.conf.template /etc/nginx/conf.d/default.conf
if [ -n $1 ]; then sed -i '1,2d' /etc/nginx/conf.d/default.conf; fi
if [[ -n $1 ]]; then sed -i '1d' /etc/nginx/conf.d/default.conf; fi`,
	"quoting": `NAME='de'fault; DIR="/etc/nginx/conf.d" # a comment
cp $DIR/$NAME.conf.template "$DIR"/default\.conf`,
}

var oraclePath = regexp.MustCompile(`(^|[\s"'=(])/(etc|usr|tmp)/`)

// TestEntrypointOracle runs the scripts with real bash and envsubst in a
// temporary tree, with a stand-in for nginx, and checks that every run
// ends in a state the reader gives: the same configuration files (a line
// the reader blanks is gone) and no other changed page. It needs bash and
// envsubst (gettext) and runs only with GRAPHVEIN_ENTRYPOINT_ORACLE set to
// the folder that holds envsubst. Never in CI.
func TestEntrypointOracle(t *testing.T) {
	tools := os.Getenv("GRAPHVEIN_ENTRYPOINT_ORACLE")
	if tools == "" {
		t.Skip("GRAPHVEIN_ENTRYPOINT_ORACLE is not set")
	}
	const dockerfile = "FROM nginx\nENV SHOP_HOST=shop\n"
	image := map[string]string{
		"/etc/nginx/nginx.conf":                   gateway.ImageNginxConf,
		"/etc/nginx/conf.d/default.conf.template": "one on;\ntwo on;\nserver {\n  listen 80;\n  location /api/ { proxy_pass http://${SHOP_HOST}:8080/$uri; }\n  # $SHOP_HOST $OTHER ${OTHER}\n}\n",
		"/usr/share/nginx/html/on.html":           "a page\n",
		"/usr/share/nginx/html/off.html":          "off\n",
	}
	runs := 0
	for name, body := range oracleScripts {
		script := "#!/usr/bin/env bash\n" + body + "\nexec nginx -g \"daemon off;\"\n"
		env, _, _ := dockerfileEnv("Dockerfile", map[string][]byte{"Dockerfile": []byte(dockerfile)})
		r := &renderer{env: map[string]*envEntry{}, image: containerNames, known: map[string]bool{"shop": true}, seen: map[string]bool{}}
		for _, e := range env {
			entry := *e
			entry.layer = layerEnvFile
			r.env[e.name] = &entry
		}
		files := map[string]gateway.NginxFile{}
		for p, c := range image {
			files[p] = gateway.NginxFile{Repo: "r" + p, Content: []byte(c)}
			if p == "/etc/nginx/nginx.conf" {
				files[p] = gateway.NginxFile{Content: []byte(c)}
			}
		}
		served := func(p string) bool { return strings.HasPrefix(p, "/usr/share/nginx/html/") }
		worlds, reason := runEntrypoint(&epReader{served: served, render: r.renderList}, script, files)
		if reason != "" {
			t.Errorf("%s: not read: %s", name, reason)
			continue
		}
		for _, key := range []string{"", "k1", "other"} {
			for _, module := range []bool{false, true} {
				runs++
				root := t.TempDir()
				write := func(p, c string) {
					full := filepath.Join(root, p)
					if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(full, []byte(c), 0o755); err != nil {
						t.Fatal(err)
					}
				}
				for p, c := range image {
					write(p, c)
				}
				write("/usr/lib/nginx/modules/x", "")
				write("/tmp/x", "")
				if module {
					write("/tmp/module.so", "binary")
				}
				write("/bin/nginx", "#!/bin/sh\nprintf '%s|' \"$@\" > \""+root+"/started\"\n")
				write("/run.sh", oraclePath.ReplaceAllString(script, "${1}"+root+"/$2/"))
				cmd := exec.Command("bash", filepath.Join(root, "run.sh"))
				cmd.Dir = root
				cmd.Env = []string{"PATH=" + filepath.Join(root, "bin") + ":" + tools + ":/usr/bin:/bin", "SHOP_HOST=shop"}
				if key != "" {
					cmd.Env = append(cmd.Env, "KEY="+key)
				}
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%s: %v\n%s", name, err, out)
				}
				if started, _ := os.ReadFile(filepath.Join(root, "started")); string(started) != "-g|daemon off;|" {
					t.Errorf("%s: nginx started with %q", name, started)
				}
				if why := matchesWorld(t, root, image, worlds, served); why != "" {
					t.Errorf("%s (KEY=%q, module %v): %s", name, key, module, why)
				}
			}
		}
	}
	t.Logf("%d scripts, %d runs", len(oracleScripts), runs)
}

// matchesWorld is "" when one of the reader's states is the tree.
func matchesWorld(t *testing.T, root string, image map[string]string, worlds []*epWorld, served func(string) bool) string {
	t.Helper()
	real := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		real[strings.ReplaceAll(strings.TrimPrefix(p, root), `\`, "/")] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	lines := func(s string) string {
		var out []string
		for _, l := range strings.Split(s, "\n") {
			if strings.TrimSpace(l) != "" {
				out = append(out, l)
			}
		}
		return strings.Join(out, "\n")
	}
	why := ""
	for _, w := range worlds {
		bad := ""
		for p, c := range real {
			if strings.HasPrefix(p, "/etc/nginx/") {
				if f, ok := w.files[p]; !ok || lines(string(f.Content)) != lines(c) {
					bad = p + " holds\n" + c + "\nread as\n" + string(f.Content)
				}
			}
			if _, written := w.written[p]; served(p) && !written && image[p] != c {
				bad = p + " changed and is not among the written files"
			}
		}
		for p := range w.files {
			if _, ok := real[p]; !ok && strings.HasPrefix(p, "/etc/nginx/") {
				bad = p + " does not exist"
			}
		}
		if bad == "" {
			return ""
		}
		why = bad
	}
	return why
}
