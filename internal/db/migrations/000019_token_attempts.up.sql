-- Count failed OTP verifications so a code is invalidated after a few wrong
-- guesses instead of being brute-forceable for its whole lifetime.
ALTER TABLE tokens ADD COLUMN attempts INT NOT NULL DEFAULT 0;
