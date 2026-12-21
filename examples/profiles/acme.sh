# Example profile. Copy to ~/.pz/profiles/acme.sh
export AWS_PROFILE=acme
export AWS_REGION=ca-central-1
export KUBECONFIG="$HOME/.kube/acme.yaml"
export PATH="$HOME/work/acme/bin:$PATH"

alias k=kubectl
alias tf=terraform

kctx() { kubectl config use-context "acme-$1"; }

# Runs once, not again in every new tmux pane.
if [[ -z "${PZ_RELOAD-}" ]]; then
  echo "acme profile loaded"
fi

# Optional: undo things pz can't track by itself.
pz_unload() {
  echo "acme profile unloaded"
}
