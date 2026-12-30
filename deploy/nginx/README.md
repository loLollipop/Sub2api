# Nginx origin deployment notes

`sub2api-origin` keeps request-body and upstream-response spill files on the
site-specific paths `/var/cache/nginx-sub2api/client_temp` and
`/var/cache/nginx-sub2api/proxy_temp`. Create those directories in the deployment
procedure with ownership and mode appropriate for the configured Nginx worker.
The repository does not create or chmod them automatically.

Set `worker_user` to the configured worker identity. Run the read-only check as
root or as that user before syntax checking and again before switching traffic.

```sh
sh deploy/tests/nginx-sub2api-origin-preflight.sh --dirs "$worker_user" /var/cache/nginx-sub2api/client_temp /var/cache/nginx-sub2api/proxy_temp
```

The isolated regression test uses only a temporary prefix and loopback Python
upstream, so it never touches the live Nginx configuration or shared cache:

```sh
bash deploy/tests/nginx-sub2api-origin-test.sh
```

The loopback check also runs on Windows with nginx on PATH via
`python deploy/tests/nginx_origin_smoke.py`. The test uses a simulated region
lookup, a local HTTP upstream and temporary files. Only Linux checks POSIX
worker permission bits. No external API key or live site is required.
