-- Retro Movies Club moved from #rmcannounce on irc.p2p-network.net to #retro-movies-announce on its
-- own network on irc.retro-movies.club (6697/TLS).
-- Only rows carrying #rmcannounce are touched so other P2P-Network indexers on the same rows keep working.

-- 0. Record every p2p-network row carrying #rmcannounce, ranked per nick so the copy prefers an enabled
--    network and channel. One row per nick is copied because UNIQUE (server, port, nick) allows only
--    one irc.retro-movies.club:6697 row per nick. Left empty when any irc.retro-movies.club row exists:
--    the user already moved over by hand or with a custom definition, and the whole migration is skipped.
CREATE TEMPORARY TABLE retromoviesclub_migration AS
SELECT
    n.id AS network_id,
    c.id AS channel_id,
    ROW_NUMBER() OVER (
        PARTITION BY COALESCE(n.nick, '')
        ORDER BY CASE WHEN n.enabled AND c.enabled THEN 0 ELSE 1 END, n.id, c.id
    ) AS rn
FROM irc_network n
JOIN irc_channel c ON c.network_id = n.id
WHERE LOWER(n.server) = 'irc.p2p-network.net'
  AND LOWER(c.name) = '#rmcannounce'
  AND NOT EXISTS (
      SELECT 1 FROM irc_network n2 WHERE LOWER(n2.server) = 'irc.retro-movies.club'
  );

-- 1. Mirror the source row as a RetroMoviesClub row. Auth carries over as is, mechanism included,
--    since the new network supports both SASL and NickServ. The P2P-Network server password and invite command do not
--    apply there, and a TLS verify skip is reset. The bouncer is turned off since it still points at
--    P2P-Network; the address is kept for the user to re-point it. Bouncer rows drop their SASL login,
--    which may belong to the bouncer. NickServ auth is kept.
INSERT INTO irc_network (
    enabled, name, server, port, tls, tls_skip_verify, pass, nick,
    auth_mechanism, auth_account, auth_password, invite_command,
    use_bouncer, bouncer_addr, bouncer_replay, bot_mode, use_proxy, proxy_id,
    created_at, updated_at
)
SELECT
    n.enabled, 'RetroMoviesClub', 'irc.retro-movies.club', 6697, true, false,
    '',
    n.nick,
    CASE WHEN n.use_bouncer AND n.auth_mechanism = 'SASL_PLAIN' THEN 'NONE' ELSE n.auth_mechanism END,
    CASE WHEN n.use_bouncer AND n.auth_mechanism = 'SASL_PLAIN' THEN '' ELSE n.auth_account END,
    CASE WHEN n.use_bouncer AND n.auth_mechanism = 'SASL_PLAIN' THEN '' ELSE n.auth_password END,
    '',
    false, n.bouncer_addr, n.bouncer_replay, n.bot_mode, n.use_proxy, n.proxy_id,
    CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
FROM irc_network n
JOIN retromoviesclub_migration m ON m.network_id = n.id AND m.rn = 1;

-- 2. Add the new channel on the matching RetroMoviesClub row, keeping enabled/detached. The channel
--    password belonged to the old channel and is dropped.
INSERT INTO irc_channel (enabled, name, password, detached, network_id)
SELECT c.enabled, '#retro-movies-announce', '', c.detached, new_n.id
FROM retromoviesclub_migration m
JOIN irc_channel c ON c.id = m.channel_id
JOIN irc_network old_n ON old_n.id = m.network_id
JOIN irc_network new_n
     ON new_n.server = 'irc.retro-movies.club'
    AND new_n.port = 6697
    AND COALESCE(new_n.nick, '') = COALESCE(old_n.nick, '')
WHERE m.rn = 1;

-- 3. Drop the stale #rmcannounce channels from the p2p-network rows.
DELETE FROM irc_channel
WHERE id IN (SELECT channel_id FROM retromoviesclub_migration);

-- 4. Remove the p2p-network rows this migration left without channels, i.e. the ones that existed
--    solely for Retro Movies Club. Rows that were already empty are kept.
DELETE FROM irc_network
WHERE id IN (SELECT network_id FROM retromoviesclub_migration)
  AND NOT EXISTS (
      SELECT 1 FROM irc_channel c WHERE c.network_id = irc_network.id
  );

DROP TABLE retromoviesclub_migration;
