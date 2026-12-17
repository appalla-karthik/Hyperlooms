-- Only invites created by a pairing-enabled workspace authorize its signer.
ALTER TABLE provider_enrollment_invites
    ADD COLUMN pairing_server_sha256 CHAR(64),
    ADD COLUMN pairing_csr_sha256 CHAR(64),
    ADD COLUMN pairing_leaf_pem VARCHAR(4096),
    ADD CONSTRAINT pairing_material_complete CHECK (
        (pairing_csr_sha256 IS NULL AND pairing_leaf_pem IS NULL)
        OR (pairing_server_sha256 IS NOT NULL AND node_id = id AND node_id IS NOT NULL
            AND pairing_csr_sha256 IS NOT NULL AND pairing_leaf_pem IS NOT NULL)
    );
