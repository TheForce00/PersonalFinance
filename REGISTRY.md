# Registry

Apps, tools and third-party dependencies used by PersonalFinance, with their licenses.
Each license was read from the project's own repository or published package.

| Name | Used for | License | Source |
| --- | --- | --- | --- |
| Laravel for Go (`go.laravel.com`) | Web framework for `apps/web` (routing, ORM, queues, auth, Inertia) | MIT (Copyright Laravel Holdings Inc.) | https://github.com/laravel/go-framework (`LICENSE.md`) |
| Go | Language and toolchain | BSD-3-Clause | https://github.com/golang/go (`LICENSE`) |
| React | Front-end UI library | MIT | https://github.com/react/react (`LICENSE`) |
| Inertia (`@inertiajs/react`) | Server-driven page routing between Go handlers and React pages | MIT | https://github.com/inertiajs/inertia (`LICENSE.md`) |
| Tailwind CSS | Styling | MIT | https://github.com/tailwindlabs/tailwindcss (`LICENSE`) |
| Vite Plus (`vite-plus`) | Front-end build, dev server, lint/format (`vp`) | MIT | https://github.com/voidzero-dev/vite-plus (`LICENSE`) |
| react-plaid-link | Opening Plaid Link from React (`usePlaidLink`, loads Plaid's `link-initialize.js` from cdn.plaid.com) | MIT (Copyright Plaid Technologies, Inc.; read from the npm package's `LICENSE`, v5.0.0) | https://github.com/plaid/react-plaid-link (`LICENSE`) |
| golang-jwt/jwt v5 (`github.com/golang-jwt/jwt/v5`) | Verifying Plaid webhook JWTs (ES256) | MIT (read from the module's `LICENSE`, v5.4.0) | https://github.com/golang-jwt/jwt (`LICENSE`) |
| Plaid API | Bank and card data (Transactions) | Not a code license: use is governed by Plaid's developer terms and policies | https://plaid.com/legal/ |

PersonalFinance itself has no license yet (all rights reserved); see the README.
