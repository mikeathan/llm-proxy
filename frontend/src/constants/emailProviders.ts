import type { EmailProviderPreset } from '../types/admin'

// Mail providers offered by the email connector's setup help. Every one is app-password sign-in over an encrypted
// connection: the connector has no OAuth and no unencrypted mode (ADR-0123). Hosts and ports are the providers' own
// published SMTP settings.
export const EMAIL_PROVIDER_PRESETS: readonly EmailProviderPreset[] = [
  {
    id: 'gmail',
    name: 'Gmail',
    host: 'smtp.gmail.com',
    security: 'tls',
    port: '465',
    passwordSteps: 'Turn on 2-Step Verification, then create an app password.',
    passwordUrl: 'https://myaccount.google.com/apppasswords',
    passwordUrlLabel: 'Create a Gmail app password',
    note: 'Google shows the 16 characters in groups of four. Paste them without the spaces. Changing your Google password revokes app passwords.',
  },
  {
    id: 'icloud',
    name: 'iCloud Mail',
    host: 'smtp.mail.me.com',
    security: 'starttls',
    port: '587',
    passwordSteps: 'Turn on two-factor authentication, then Sign-In and Security, App-Specific Passwords.',
    passwordUrl: 'https://account.apple.com',
    passwordUrlLabel: 'Open your Apple Account',
    note: 'The username is the full address, such as name@icloud.com.',
  },
  {
    id: 'fastmail',
    name: 'Fastmail',
    host: 'smtp.fastmail.com',
    security: 'tls',
    port: '465',
    passwordSteps: 'Settings, Privacy & Security, then create an app password for SMTP.',
    note: 'The password is shown once. SMTP is not included in every plan.',
  },
  {
    id: 'yahoo',
    name: 'Yahoo Mail',
    host: 'smtp.mail.yahoo.com',
    security: 'tls',
    port: '465',
    passwordSteps: 'Account info, Security, Generate app password.',
    note: 'Turn on two-step verification first if the option is missing.',
  },
]

// Providers that need a sign-in this connector does not have, so no settings are offered for them.
export const EMAIL_UNSUPPORTED_PROVIDERS = ['Outlook.com', 'Microsoft 365'] as const
