// Package registry lists every tool adapter compiled into spellgen. Adding a
// tool is a single entry here plus its adapter package.
package registry

import (
	"spell/indexers/apt"
	"spell/indexers/awk"
	"spell/indexers/awscli"
	"spell/indexers/az"
	"spell/indexers/cloudflare"
	"spell/indexers/cmake"
	"spell/indexers/curl"
	"spell/indexers/docker"
	"spell/indexers/find"
	"spell/indexers/flyctl"
	"spell/indexers/gcloud"
	"spell/indexers/gh"
	"spell/indexers/git"
	"spell/indexers/gpg"
	"spell/indexers/grep"
	"spell/indexers/hashcat"
	"spell/indexers/helm"
	"spell/indexers/hydra"
	"spell/indexers/john"
	"spell/indexers/kubectl"
	"spell/indexers/nc"
	"spell/indexers/netlify"
	"spell/indexers/nikto"
	"spell/indexers/nmap"
	"spell/indexers/openssl"
	"spell/indexers/railway"
	"spell/indexers/rclone"
	"spell/indexers/render"
	"spell/indexers/sed"
	"spell/indexers/socat"
	"spell/indexers/sqlmap"
	"spell/indexers/ssh"
	"spell/indexers/stripe"
	"spell/indexers/supabase"
	"spell/indexers/svn"
	"spell/indexers/tcpdump"
	"spell/indexers/terraform"
	"spell/indexers/tshark"
	"spell/indexers/vercel"
	"spell/internal/spellbook"
)

// Adapters returns the registered adapters in deterministic order.
func Adapters() []spellbook.Adapter {
	return []spellbook.Adapter{
		git.New(),
		awscli.New(),
		apt.New(),
		cloudflare.New(),
		render.New(),
		gh.New(),
		docker.New(),
		kubectl.New(),
		curl.New(),
		terraform.New(),
		vercel.New(),
		netlify.New(),
		flyctl.New(),
		railway.New(),
		supabase.New(),
		helm.New(),
		stripe.New(),
		rclone.New(),
		az.New(),
		gcloud.New(),
		awk.New(),
		cmake.New(),
		find.New(),
		gpg.New(),
		grep.New(),
		hashcat.New(),
		hydra.New(),
		john.New(),
		nc.New(),
		nikto.New(),
		nmap.New(),
		openssl.New(),
		sed.New(),
		socat.New(),
		sqlmap.New(),
		ssh.New(),
		svn.New(),
		tcpdump.New(),
		tshark.New(),
	}
}
