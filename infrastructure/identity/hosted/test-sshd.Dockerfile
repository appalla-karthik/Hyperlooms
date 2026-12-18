FROM alpine:3.23@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2
RUN apk add --no-cache openssh-server openssh-keygen && adduser -D tunnel && passwd -d tunnel
CMD ["sh","-ec","test -f /etc/ssh/ssh_host_ed25519_key || ssh-keygen -A; exec /usr/sbin/sshd -D -e -o PasswordAuthentication=no -o KbdInteractiveAuthentication=no -o AllowTcpForwarding=local -o PermitOpen=127.0.0.1:3306"]
