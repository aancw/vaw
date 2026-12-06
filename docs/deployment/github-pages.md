# GitHub Pages

An optional content-repository workflow template is available at [`examples/github-pages.yml`](../../examples/github-pages.yml). Copy it to `.github/workflows/pages.yml` in the content repository, pin a published generator release, and select **GitHub Actions** as the Pages build and deployment source. It builds with the same verified `vaw.lock` bootstrap and deploys the resulting static artifact using GitHub's [supported workflow](https://docs.github.com/en/pages/getting-started-with-github-pages/using-custom-workflows-with-github-pages).

For project sites, set `site.base_url` to `https://USER.github.io/REPOSITORY/`. For a root custom domain, use the domain root instead. Verify nested direct navigation and refresh. Generated pages are conventional directory indexes, not an SPA. This generator does not commit or push files, create repositories, or configure accounts automatically. The workflow has not been run against a hosted repository from this workspace.
