//! The Remote server this app talks to: reading its address, deciding which
//! addresses belong to it and checking it answers.

use std::{fs, path::Path, time::Duration};
use url::{Host, Url};

/// Where versions of the app before accounts remembered their one server.
const FILE: &str = "server.json";

#[derive(serde::Deserialize)]
struct Saved {
    server: String,
}

/// Reads what someone typed into the address field and returns the server's
/// origin. A path, such as a pasted chat link, is dropped. Only HTTPS is
/// accepted; development builds also take plain HTTP on this computer.
pub fn parse(input: &str) -> Result<Url, String> {
    const HELP: &str = "Enter an HTTPS server address, such as https://remote.example.com.";
    let input = input.trim();
    if input.is_empty() || input.chars().any(|c| c.is_whitespace() || c == '\\') {
        return Err(HELP.into());
    }
    let url = if input.contains("://") {
        Url::parse(input)
    } else {
        Url::parse(&format!("https://{input}"))
    }
    .map_err(|_| HELP.to_string())?;
    let secure = url.scheme() == "https"
        || (cfg!(debug_assertions) && url.scheme() == "http" && is_loopback(&url));
    if !secure || url.host().is_none() || !url.username().is_empty() || url.password().is_some() {
        return Err(HELP.into());
    }
    Url::parse(&url.origin().ascii_serialization()).map_err(|_| HELP.into())
}

fn is_loopback(url: &Url) -> bool {
    match url.host() {
        Some(Host::Domain(name)) => name == "localhost",
        Some(Host::Ipv4(ip)) => ip.is_loopback(),
        Some(Host::Ipv6(ip)) => ip.is_loopback(),
        None => false,
    }
}

/// Whether `url` is the server itself or one of its hosts, such as a project
/// preview or an application.
pub fn owns(server: &Url, url: &Url) -> bool {
    if url.scheme() != server.scheme()
        || url.port_or_known_default() != server.port_or_known_default()
    {
        return false;
    }
    match (server.host(), url.host()) {
        (Some(Host::Domain(base)), Some(Host::Domain(host))) => {
            host == base || host.ends_with(&format!(".{base}"))
        }
        (base, host) => base.is_some() && base == host,
    }
}

/// The page a `remote://chats/<id>` link opens, as a path on the server.
pub fn link_path(link: &Url) -> Option<String> {
    let id = link.path().trim_matches('/');
    let valid = link.scheme() == "remote"
        && link.host_str() == Some("chats")
        && (4..=32).contains(&id.len())
        && id.bytes().all(|b| matches!(b, b'0'..=b'9' | b'a'..=b'f'));
    valid.then(|| format!("/chats/{id}"))
}

/// Asks the server for its sign-in status, so a wrong address or an
/// unreachable server is reported before a window opens on it.
pub async fn check(server: &Url) -> Result<(), String> {
    let client = reqwest::Client::builder()
        .timeout(Duration::from_secs(10))
        .redirect(reqwest::redirect::Policy::none())
        .build()
        .map_err(|error| error.to_string())?;
    let response = client
        .get(server.join("/auth/me").map_err(|error| error.to_string())?)
        .send()
        .await
        .map_err(|_| "Could not reach that server. Check the address and your connection.")?;
    let body = response.bytes().await.map_err(|error| error.to_string())?;
    let is_remote = serde_json::from_slice::<serde_json::Value>(&body)
        .is_ok_and(|status| status["authenticated"].is_boolean());
    if is_remote {
        Ok(())
    } else {
        Err("That address did not answer as a Remote server.".into())
    }
}

/// The server remembered in `directory`, if one was saved and still reads as an address.
pub fn load(directory: &Path) -> Option<Url> {
    let bytes = fs::read(directory.join(FILE)).ok()?;
    let saved: Saved = serde_json::from_slice(&bytes).ok()?;
    parse(&saved.server).ok()
}

#[cfg(test)]
mod tests {
    use super::*;

    fn url(value: &str) -> Url {
        Url::parse(value).unwrap()
    }

    #[test]
    fn reads_an_address_as_its_origin() {
        for input in [
            "remote.example.com",
            " https://remote.example.com/ ",
            "https://remote.example.com/chats/abcd1234?x=1#y",
            "HTTPS://Remote.Example.com:443",
        ] {
            assert_eq!(
                parse(input).unwrap(),
                url("https://remote.example.com/"),
                "{input}"
            );
        }
        assert_eq!(
            parse("host.test:8443").unwrap().as_str(),
            "https://host.test:8443/"
        );
    }

    #[test]
    fn refuses_unsafe_addresses() {
        for input in [
            "",
            "http://remote.example.com",
            "ftp://remote.example.com",
            "https://user:pass@remote.example.com",
            "https://remote.example.com\\@evil.test",
            "two words",
        ] {
            assert!(parse(input).is_err(), "{input}");
        }
    }

    #[test]
    fn owns_only_the_server_and_its_subdomains() {
        let server = url("https://remote.example.com");
        for owned in [
            "https://remote.example.com/settings",
            "https://app--3000.dev.remote.example.com/",
        ] {
            assert!(owns(&server, &url(owned)), "{owned}");
        }
        for foreign in [
            "http://remote.example.com/",
            "https://remote.example.com:8443/",
            "https://example.com/",
            "https://evilremote.example.com/",
            "https://remote.example.com.evil.test/",
        ] {
            assert!(!owns(&server, &url(foreign)), "{foreign}");
        }
    }

    #[test]
    fn opens_only_chat_links() {
        assert_eq!(
            link_path(&url("remote://chats/0af3")).as_deref(),
            Some("/chats/0af3")
        );
        for link in [
            "remote://chats/xyz1",
            "remote://chats/abc",
            "remote://chats/0af3/../../auth/logout",
            "remote://settings/0af3",
            "https://chats/0af3",
        ] {
            assert_eq!(link_path(&url(link)), None, "{link}");
        }
    }
}
