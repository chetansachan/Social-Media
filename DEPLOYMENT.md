# Deployment

Hosted on [Render](https://render.com) on the free plan (region: `oregon`), one service per component.

| Component | Render service | Type | URL |
| --- | --- | --- | --- |
| API | `socialflow-api` | Web service (Docker) | https://socialflow-probe.onrender.com |
| Web app | `socialflow-web` | Web service (Docker) | https://socialflow-web-pbdc.onrender.com |

## How deploys work

- Every push to `master` on `https://github.com/chetansachan/Social-Media` triggers an automatic deploy of both services (`autoDeploy: yes`).
- Free instances sleep after a period of inactivity; the first request after a sleep takes 30-60 seconds while the container starts. The URL itself does not expire.
- Health check: `GET /healthz` (or the service root) on the API host.

## Manual redeploy

```bash
# Push the latest code; Render picks it up automatically.
git push origin master
```

Or trigger a deploy from the Render dashboard / API (`POST /v1/services/{id}/deploys`).
