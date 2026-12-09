# Security Policy

PersonalFinance handles bank data, so security reports are taken seriously.

## Reporting a vulnerability

Please report vulnerabilities **privately** through GitHub's private vulnerability
reporting: open the repository's **Security** tab and choose **Report a vulnerability**
(https://github.com/TheForce00/PersonalFinance/security/advisories/new).

Include what you found, how to reproduce it, and the impact you expect. You will get a
reply as soon as possible, and a fix will be coordinated with you before anything is
disclosed.

## Please do not post publicly

Do not open a public issue, pull request or discussion for a security problem, and never
post any of the following anywhere public:

- Secrets: Plaid client IDs or secrets, access tokens, `APP_KEY`, `.env` contents
- Real financial data: account numbers, balances, transactions, institution logins
- Personal data of any user

If you come across a secret committed to this repository, report it privately as above.

## Scope

This is a personal project in early development; there is no bug bounty.
