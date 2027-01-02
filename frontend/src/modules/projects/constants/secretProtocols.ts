/** Protocols that Remote can authenticate for a project. */
export const SECRET_PROTOCOLS = [
  { value: "http", label: "HTTP / HTTPS (default)", port: "" },
  { value: "ssh", label: "SSH / SFTP", port: "22" },
  { value: "postgresql", label: "PostgreSQL", port: "5432" },
  { value: "mysql", label: "MySQL", port: "3306" },
  { value: "email", label: "Email (SMTP + IMAP)", port: "993" },
  { value: "smtp", label: "SMTP", port: "465" },
  { value: "imap", label: "IMAP", port: "993" },
] as const;
