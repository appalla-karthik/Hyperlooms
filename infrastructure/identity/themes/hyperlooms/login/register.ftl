<#import "template.ftl" as layout>
<#import "user-profile-commons.ftl" as profileFields>
<#import "register-commons.ftl" as registration>
<#import "field.ftl" as field>
<#import "buttons.ftl" as buttons>
<#import "password-validation.ftl" as validator>
<#import "social-providers.ftl" as providers>
<@layout.registrationLayout displayMessage=messagesPerField.exists("global") displayRequiredFields=true; section>
  <#if section == "header">
    ${messageHeader!msg("registerTitle")}
  <#elseif section == "form">
    <form id="kc-register-form" action="${url.registrationAction}" method="post" class="${properties.kcFormClass!}">
      <#if !passwordRequired??>
        <p class="instruction">We’ll email you a link to verify your address and set a password.</p>
      </#if>
      <@profileFields.userProfileFormFields; callback, attribute>
      </@profileFields.userProfileFormFields>
      <#if passwordRequired??>
        <@field.password name="password" label=msg("password") required=true autocomplete="new-password"/>
        <@field.password name="password-confirm" label=msg("passwordConfirm") required=true autocomplete="new-password"/>
      </#if>
      <@registration.termsAcceptance/>
      <#if recaptchaRequired??>
        <div class="g-recaptcha" data-size="compact" data-sitekey="${recaptchaSiteKey}" data-action="${recaptchaAction}"></div>
      </#if>
      <@buttons.button id="kc-submit" label=(passwordRequired??)?then("doRegister", "sendVerificationLink")/>
      <div id="kc-form-options"><a href="${url.loginUrl}">${msg("backToLogin")}</a></div>
    </form>
    <#-- Bind password policy validation only when a password field is present. -->
    <#if passwordRequired??>
      <@validator.templates/>
      <@validator.script field="password"/>
    </#if>
  <#elseif section == "socialProviders" && social.providers?? && social.providers?has_content>
    <@providers.show social=social/>
  </#if>
</@layout.registrationLayout>
