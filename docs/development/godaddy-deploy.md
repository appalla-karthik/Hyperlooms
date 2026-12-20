# GoDaddy Node.js deployment

Edit the website in `apps/web` on the normal development branches. After a push to
`main`, Engineering quality builds the standalone Node 22 package, checks the home
page, console and favicon, and waits for the other checks. On success it updates
`deploy/godaddy` only when the packaged tree changes.

In GoDaddy's existing Hyperlooms app, connect GitHub to
`appalla-karthik/Hyperlooms`, choose `deploy/godaddy` and use the repository root.
Pull into **Update Preview**. Keep secrets in the hosting settings. Verify the
homepage, tab icon, sign-in and console before selecting **Publish to Live**.
GitHub Actions never publishes the site.

Treat the generated branch as read-only. Pushing edits from GoDaddy back to it
will stop automated updates. If the interface only offers to create a repository
or push local files, use the ZIP instead.

For a manual upload, download the `hyperlooms-godaddy` artifact from the successful
workflow and extract the outer archive. Upload the inner `hyperlooms-godaddy.zip`
with `package.json` at its root. To generate the same package locally, use a clean
checkout of the desired commit and run `python scripts/package-godaddy.py`.
