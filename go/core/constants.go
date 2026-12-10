package core

// notInAnArchivedAccount is an SQL condition on a row called conversations: its account still syncs.
const notInAnArchivedAccount = "conversations.account_id NOT IN (SELECT id FROM accounts WHERE archived_at IS NOT NULL)"

// notFromABlockedSender is an SQL condition on a message called newest.
const notFromABlockedSender = `
    newest.sender_address NOT IN (SELECT sender_or_domain FROM sender_decisions WHERE decision = 'blocked')
    AND '@' || substr(newest.sender_address, instr(newest.sender_address, '@') + 1)
        NOT IN (SELECT sender_or_domain FROM sender_decisions WHERE decision = 'blocked')`

const secondsToUndoSend = 10
