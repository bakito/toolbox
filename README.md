[![Coverage Status](https://coveralls.io/repos/github/bakito/toolbox/badge.svg?branch=main&service=github)](https://coveralls.io/github/bakito/toolbox?branch=main)

# toolbox

🧰 A little toolbox to help fetch tools

## Installation

### Linux

```bash
curl -sSL https://raw.githubusercontent.com/bakito/toolbox/refs/heads/main/install.sh | sh
```

### Brew

```bash
# Add the tap
brew tap bakito/tap
brew trust bakito/tap

# install toolbox 
brew install --cask toolbox
```

### Verify release artifacts (build provenance)

Releases are built by GitHub Actions. Every binary and release archive gets a signed
[SLSA build provenance](https://slsa.dev/spec/v1.0/provenance) attestation via
[GitHub artifact attestations](https://docs.github.com/en/actions/security-for-github-actions/using-artifact-attestations).
The attestations are listed under [Attestations](https://github.com/bakito/toolbox/attestations).

Verify a downloaded archive, or the binary extracted from it, with the [GitHub CLI](https://cli.github.com):

```bash
# release archive
gh attestation verify toolbox_<version>_linux_amd64.tar.gz --repo bakito/toolbox

# extracted binary
gh attestation verify ~/bin/toolbox --repo bakito/toolbox
```

The binaries installed via `install.sh` or Homebrew are the same attested binaries, so you can verify them too.

## Fetch tools

```text
Fetch all tools

Usage:
  toolbox fetch [flags]

Flags:
  -c, --config string   The config file to be used. (default 1. '.toolbox.yaml' current dir, 2. '~/.config/toolbox.yaml', 3. '~/.toolbox.yaml')
  -h, --help            help for fetch
```

### ~/.config/toolbox.yaml / ~/.toolbox.yaml

```yaml
tools:
  kubexporter:
    github: bakito/kubexporter
  upx:
    github: upx/upx
  kubectx:
    github: ahmetb/kubectx
    additional:
      - kubens
  kubectl:
    downloadURL: https://dl.k8s.io/release/{{ .Version }}/bin/{{ .OS }}/{{ .Arch }}/kubectl{{ .FileExt }}
    version: https://storage.googleapis.com/kubernetes-release/release/stable.txt
  helm:
    github: helm/helm
    downloadURL: https://get.helm.sh/helm-{{ .Version }}-{{ .OS }}-{{ .Arch }}.tar.gz
  jq:
    github: stedolan/jq
  yq:
    github: mikefarah/yq
  vault:
    github: hashicorp/vault
    downloadURL: https://releases.hashicorp.com/vault/{{ .VersionNum }}/vault_{{ .VersionNum }}_{{ .OS }}_{{ .Arch }}.zip
  terraform:
    github: hashicorp/terraform
    downloadURL: https://releases.hashicorp.com/terraform/{{ .VersionNum }}/terraform_{{ .VersionNum }}_{{ .OS }}_{{ .Arch }}.zip
    version: 1.8.5 # pin to version 1.8.5
    check: --version # use a check command to verify the tool is working correctly
  jf:
    github: jfrog/jfrog-cli
    downloadURL: https://releases.jfrog.io/artifactory/jfrog-cli/v2-jf/{{ .VersionNum }}/jfrog-cli-{{ .OS }}-{{ .Arch }}/jf{{ .FileExt }}
  kind:
    github: kubernetes-sigs/kind
  minikube:
    github: kubernetes/minikube
  gh:
    github: cli/cli
  golangci-lint:
    github: golangci/golangci-lint
    releasePattern: ^v1\. # optional: only versions matching this regex are considered as latest (non semver versions are always ignored)
target: /home/xyz/bin
upx: false # if enabled and upx is installed, the tools will be upx compressed.
```

## GitHub Authentication

When fetching tools from GitHub, it is recommended to use a GitHub API token to avoid rate limiting.
`toolbox fetch` uses the first token found in:

1. The token file `~/.config/toolbox/github-token`, containing only the token
2. The configuration field `githubApiToken` (**deprecated**, move the token to the token file)
3. The environment variable `GITHUB_TOKEN`

Create the token file so that only your user can read it:

```sh
mkdir -p ~/.config/toolbox
(umask 077 && cat > ~/.config/toolbox/github-token) # paste the token, then press Enter and Ctrl-D
chmod 600 ~/.config/toolbox/github-token
```

If you sync or publish `~/.config` (e.g. in a dotfiles repository), make sure to exclude this file.

## Generate Makefile go tool install tasks

```text
Adds tools to a Makefile

Usage:
  toolbox makefile [tools] [flags]

Flags:
  -f, --file string       The Makefile path to generate tools in (default "Makefile")
  -h, --help              help for makefile
      --renovate          If enables, renovate config is added to the Makefile (renovate.json file, if existing)
      --toolchain string[="go.mod"]  If set, use the specified Go version (numeric semver, e.g. 1.27.3);
                                     a bare flag reads the version from go.mod
      --tools-go string   The tools.go file to check for tools dependencies (default "tools.go")
```

### Initialize

Run the following to prepare the initial setup.

```bash
toolbox makefile -f Makefile
```

### Example:

```bash
toolbox makefile -f ./Makefile \
    github.com/bakito/semver \
    github.com/golangci/golangci-lint/cmd/golangci-lint
```

```Makefile
## toolbox - start
## Current working directory
LOCALDIR ?= $(shell which cygpath > /dev/null 2>&1 && cygpath -m $$(pwd) || pwd)
## Location to install dependencies to
LOCALBIN ?= $(LOCALDIR)/bin
$(LOCALBIN):
	mkdir -p $(LOCALBIN)

## Tool Binaries
SEMVER ?= $(LOCALBIN)/semver
TOOLBOX ?= $(LOCALBIN)/toolbox
CONTROLLER_GEN ?= $(LOCALBIN)/controller-gen

## Tool Versions
SEMVER_VERSION ?= v1.1.3
TOOLBOX_VERSION ?= v0.2.4
CONTROLLER_GEN_VERSION ?= v0.10.0

## Tool Installer
.PHONY: semver
semver: $(SEMVER) ## Download semver locally if necessary.
$(SEMVER): $(LOCALBIN)
	test -s $(LOCALBIN)/semver || GOBIN=$(LOCALBIN) go install github.com/bakito/semver@$(SEMVER_VERSION)
.PHONY: toolbox
toolbox: $(TOOLBOX) ## Download toolbox locally if necessary.
$(TOOLBOX): $(LOCALBIN)
	test -s $(LOCALBIN)/toolbox || GOBIN=$(LOCALBIN) go install github.com/bakito/toolbox@$(TOOLBOX_VERSION)
.PHONY: controller-gen
controller-gen: $(CONTROLLER_GEN) ## Download controller-gen locally if necessary.
$(CONTROLLER_GEN): $(LOCALBIN)
	test -s $(LOCALBIN)/controller-gen || GOBIN=$(LOCALBIN) go install sigs.k8s.io/controller-tools/cmd/controller-gen@$(CONTROLLER_GEN_VERSION)

## Update Tools
.PHONY: update-toolbox-tools
update-toolbox-tools:
	@rm -f \
		$(LOCALBIN)/semver \
		$(LOCALBIN)/toolbox \
		$(LOCALBIN)/controller-gen
	toolbox makefile -f $(LOCALDIR)/Makefile \
		github.com/bakito/semver \
		github.com/bakito/toolbox \
		sigs.k8s.io/controller-tools/cmd/controller-gen@github.com/kubernetes-sigs/controller-tools
## toolbox - end

```
