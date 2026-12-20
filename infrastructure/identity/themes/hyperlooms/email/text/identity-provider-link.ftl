<#ftl output_format="plainText">
<#assign provider = (identityProviderAlias == "github")?then("GitHub", identityProviderDisplayName)>
Link ${provider} to Hyperlooms

Only confirm if you want to sign in to your Hyperlooms account with the ${provider} account ${identityProviderContext.username}.

${link}

This link expires in ${linkExpirationFormatter(linkExpiration)}.
If you didn’t request this, ignore this email. Your accounts will stay separate.

hyperlooms.
Big ideas. Shared power.
