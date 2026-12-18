# Regenerates docs/demo.gif with VHS (https://github.com/charmbracelet/vhs).
# Run from the repo root against a throwaway cluster:
#
#   k3d cluster create freya-demo --kubeconfig-update-default=false
#   k3d kubeconfig get freya-demo > /tmp/freya-demo.yaml
#   KUBECONFIG=/tmp/freya-demo.yaml kubectl apply -f docs/demo-cluster.yaml
#   go build -o /tmp/freya . && KUBECONFIG=/tmp/freya-demo.yaml PATH=/tmp:$PATH vhs docs/demo.tape
#   k3d cluster delete freya-demo

Output docs/demo.gif

Set Shell "bash"
Set FontSize 15
Set Width 1300
Set Height 700
Set Padding 24
Set LineHeight 1.0
Set Theme "Catppuccin Mocha"
Set TypingSpeed 60ms

Hide
Type "PS1='$ ' && clear"
Enter
Show

Type "freya"
Sleep 400ms
Enter
Sleep 1.5s
# context → namespaces
Enter
Sleep 2.5s
# namespaces → services; uncheck payments/fraud-check (no pods)
Enter
Sleep 2.5s
Down
Sleep 300ms
Down
Sleep 300ms
Space
Sleep 1.5s
# forward
Enter
Sleep 7s
Type "q"
Sleep 1.5s
