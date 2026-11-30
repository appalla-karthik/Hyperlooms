-- Bounds the signed-in owner's recent pairing view and active-invite quota lookup.
CREATE INDEX provider_enrollment_invites_owner_created_idx
    ON provider_enrollment_invites (owner_subject, created_at DESC, id DESC);
