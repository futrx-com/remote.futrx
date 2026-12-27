//! The accounts this app knows: a server and, once signed in, the email used
//! there. Kept in `~/remote/accounts.json`. Passwords are never seen or kept:
//! people sign in on the server's own page, and each account's window keeps
//! its own cookies.

use std::{fs, path::Path};
use url::Url;

use crate::server;

const FILE: &str = "accounts.json";

#[derive(Clone, serde::Serialize, serde::Deserialize)]
pub struct Account {
    /// Never reused, as it names the account's window and cookie store.
    pub id: u32,
    pub server: String,
    #[serde(default)]
    pub email: Option<String>,
}

impl Account {
    /// The server's name, without the scheme.
    pub fn host(&self) -> String {
        Url::parse(&self.server)
            .ok()
            .and_then(|url| url.host_str().map(str::to_string))
            .unwrap_or_else(|| self.server.clone())
    }

    /// What the menus call it.
    pub fn name(&self) -> String {
        let host = self.host();
        match &self.email {
            Some(email) => format!("{email} — {host}"),
            None => host,
        }
    }
}

#[derive(Default, serde::Serialize, serde::Deserialize)]
pub struct Accounts {
    pub list: Vec<Account>,
    /// The one last looked at.
    current: u32,
    /// The highest id handed out.
    last_id: u32,
}

/// The first account lives in the window and cookie store the app had before
/// there were accounts, so that it stays signed in.
pub fn label(id: u32) -> String {
    match id {
        1 => "main".into(),
        _ => format!("account-{id}"),
    }
}

pub fn id(label: &str) -> Option<u32> {
    match label {
        "main" => Some(1),
        _ => label.strip_prefix("account-")?.parse().ok(),
    }
}

impl Accounts {
    /// Reads the file, or starts from the one server an earlier version of the
    /// app remembered in `before`.
    pub fn load(directory: &Path, before: Option<&Path>) -> Self {
        if let Ok(bytes) = fs::read(directory.join(FILE)) {
            return serde_json::from_slice(&bytes).unwrap_or_else(|error| {
                eprintln!("could not read the accounts: {error}");
                Self::default()
            });
        }
        let mut accounts = Self::default();
        if let Some(server) = before.and_then(server::load) {
            let id = accounts.new_id();
            accounts.put(id, &server);
        }
        accounts
    }

    pub fn save(&self, directory: &Path) -> std::io::Result<()> {
        fs::create_dir_all(directory)?;
        fs::write(directory.join(FILE), serde_json::to_vec_pretty(self)?)
    }

    pub fn new_id(&mut self) -> u32 {
        self.last_id += 1;
        self.last_id
    }

    pub fn get(&self, id: u32) -> Option<&Account> {
        self.list.iter().find(|account| account.id == id)
    }

    fn get_mut(&mut self, id: u32) -> Option<&mut Account> {
        self.list.iter_mut().find(|account| account.id == id)
    }

    pub fn current(&self) -> Option<&Account> {
        self.get(self.current).or_else(|| self.list.first())
    }

    pub fn select(&mut self, id: u32) {
        if self.get(id).is_some() {
            self.current = id;
        }
    }

    /// Remembers that account `id` is on `server`.
    pub fn put(&mut self, id: u32, server: &Url) {
        let server = server.origin().ascii_serialization();
        match self.get_mut(id) {
            Some(account) if account.server == server => {}
            Some(account) => {
                account.server = server;
                account.email = None;
            }
            None => self.list.push(Account {
                id,
                server,
                email: None,
            }),
        }
    }

    /// Whether this changed anything.
    pub fn set_email(&mut self, id: u32, email: &str) -> bool {
        match self.get_mut(id) {
            Some(account) if account.email.as_deref() != Some(email) => {
                account.email = Some(email.into());
                true
            }
            _ => false,
        }
    }

    pub fn remove(&mut self, id: u32) {
        self.list.retain(|account| account.id != id);
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn directory(name: &str) -> std::path::PathBuf {
        std::env::temp_dir().join(format!("remote-accounts-{name}-{}", std::process::id()))
    }

    #[test]
    fn keeps_several_accounts() {
        let directory = directory("several");
        let mut accounts = Accounts::load(&directory, None);
        for address in ["https://one.example.com", "https://two.example.com"] {
            let id = accounts.new_id();
            accounts.put(id, &Url::parse(address).unwrap());
        }
        accounts.select(2);
        assert!(accounts.set_email(2, "me@example.com"));
        assert!(!accounts.set_email(2, "me@example.com"));
        accounts.save(&directory).unwrap();

        let mut read = Accounts::load(&directory, None);
        assert_eq!(
            read.current().unwrap().name(),
            "me@example.com — two.example.com"
        );
        read.remove(2);
        assert_eq!(read.current().unwrap().name(), "one.example.com");
        assert_eq!(read.new_id(), 3, "a removed id is not given out again");
        fs::remove_dir_all(directory).unwrap();
    }

    #[test]
    fn takes_over_the_server_remembered_before() {
        let directory = directory("before");
        fs::create_dir_all(&directory).unwrap();
        fs::write(
            directory.join("server.json"),
            r#"{"server":"https://one.example.com"}"#,
        )
        .unwrap();
        let accounts = Accounts::load(&directory.join("none"), Some(&directory));
        assert_eq!(accounts.current().unwrap().id, 1);
        assert_eq!(label(1), "main");
        assert_eq!(id(&label(7)), Some(7));
        fs::remove_dir_all(directory).unwrap();
    }
}
