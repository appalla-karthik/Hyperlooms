<#import "hyperlooms.ftl" as layout>
<#assign provider = (identityProviderAlias == "github")?then("GitHub", identityProviderDisplayName)>
<@layout.action
  title="Link ${provider} to Hyperlooms"
  description="Only confirm if you want to sign in to your Hyperlooms account with the ${provider} account ${identityProviderContext.username}."
  button="Link ${provider} account"
  notice="If you didn’t request this, ignore this email. Your accounts will stay separate."/>
