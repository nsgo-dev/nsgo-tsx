# Public docs

The guides the website publishes at <https://nsgo.dev/tsx/docs/>, for people building apps and signed packages with NSGo TSX. They read as they are on GitHub; [nsgo-website](https://github.com/nsgo-dev/nsgo-website) builds them into the site.

- Each language's folder mirrors `en/` path for path. A page missing in a language shows the English one there, with a notice.
- Front matter gives each page its `title`, an optional `description`, its sidebar `group` in the page's language, and its `order` in the sidebar. Pages without a group come first.
- `index.md` is the docs' first page. Link between pages with relative `.md` links (`[Signed packages](packages.md)`); the site rewrites them.
- The layout shows the title and description, so a page's body starts at `##`.
- Keep each page within 16 KiB and focused on one subject.

How NSGo TSX works internally stays in [ARCHITECTURE.md](../../ARCHITECTURE.md) and `docs/architecture/`.
