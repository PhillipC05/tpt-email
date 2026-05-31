# Who is TFEP for?

Most people don't realise how broken email actually is. Anyone can send a message pretending to be your bank, your boss, or your doctor. There is no built-in way to verify that an email came from who it claims. Spam filters and phishing warnings are patches on a 50-year-old problem.

TFEP fixes this at the protocol level. The result is a verified, spam-resistant communication layer that opens up use cases that simply aren't possible with regular email.

---

## Professional and legal communication

When identity is on the line, regular email isn't good enough.

- **Lawyers** exchanging contracts and sensitive documents can prove beyond doubt who sent what and when
- **Accountants and financial advisers** can communicate with clients without impersonation risk
- **HR departments** sending offer letters, termination notices, or salary information have cryptographic proof of delivery and sender
- **Notaries and signatories** can attach verified identity to digital correspondence

Today these workflows either rely on expensive e-signature platforms or accept the identity risk of plain email. TFEP makes verified identity free and built-in.

---

## Healthcare

Healthcare is one of the most phishing-targeted industries in the world, and the consequences of a spoofed message can be life-threatening.

- **Doctors and hospitals** communicating patient referrals, lab results, or prescriptions know they're talking to who they think they are
- **Patients** receiving instructions or results from their provider can verify the message is genuine
- **Pharmacies** receiving prescriptions electronically can verify sender identity cryptographically

HIPAA and similar regulations demand confidentiality. TFEP adds verifiable identity on top of that.

---

## Journalism and whistleblowing

Journalists need to know their sources are who they claim to be. Sources need to know they're talking to a real journalist, not law enforcement or a bad actor.

- A journalist at a verified `.tpt` address can prove their identity to a source before any sensitive information is shared
- Sources can communicate knowing the recipient's identity is cryptographically bound to their domain
- Editorial teams can coordinate internally over a verified private network

SecureDrop and similar tools solve part of this. TFEP extends verified identity to everyday communication without requiring Tor or special infrastructure.

---

## Organisations tired of phishing their own staff

Internal phishing — where attackers impersonate executives or IT departments to trick employees — costs organisations billions every year.

- A company running its own TFEP gateway can enforce verified sender identity for all internal email
- Employees know that any message claiming to be from the CEO actually came from the CEO's verified key
- Onboarding, HR communications, and IT instructions are impossible to spoof

This doesn't require replacing the company's existing email. TFEP gateways are fully backward-compatible with regular SMTP — you add verification on top of what you already have.

---

## Education

Universities and schools have the same phishing problem as corporations, with the added complexity of a large, constantly-rotating user base.

- Students get a permanent verified identity — `student@university.tpt` — that stays with them after graduation
- Institutions can send verified communications (exam results, financial aid, official notices) that can't be spoofed
- Academic credentials and references gain an auditable chain of identity

---

## Sovereign community networks

Some communities want to own their own communication infrastructure rather than depend on Google, Microsoft, or any other corporate platform.

- A **town or municipality** can run a TFEP gateway for local government, schools, and residents — entirely self-hosted, no third party with access to the data
- A **cooperative or community organisation** can run verified email for its members with a one-time setup
- A **religious institution, club, or association** can give members permanent verified identities at no recurring cost

The `.tpt` domain model — one fee, owned forever — fits this perfectly. There are no annual renewal invoices, no registrar that can revoke the name, and no dependency on a corporation's continued existence.

---

## Developers and technical communities

The people best positioned to adopt TFEP early are also the ones who understand most clearly why it matters.

- Open source projects can give contributors verified identities, making code review and project governance more trustworthy
- Security researchers can communicate with a verifiable identity that doesn't rely on PGP key management complexity
- Developer communities tired of email being broken can dogfood a better system and build tooling on top of it

TFEP is to email what HTTPS was to HTTP — not a replacement, but a verified layer on top of something that was built without security in mind.

---

## The bigger picture

The reason more people don't use something like this isn't that the need doesn't exist. It's that until now, there was no simple, open-source, self-hostable implementation that anyone could run.

PGP has existed for 30 years and never achieved mainstream adoption because it was too complex. TFEP is designed to make verification invisible — it happens automatically at the protocol level, not as an extra step users have to remember.

The goal isn't to replace email. It's to make the email you already send trustworthy.
