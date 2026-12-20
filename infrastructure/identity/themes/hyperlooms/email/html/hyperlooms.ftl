<#ftl output_format="HTML" auto_esc=true>
<#macro action title description button notice>
<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>${title} | Hyperlooms</title>
  <style>
    @media only screen and (max-width:480px) {
      .outer { padding:16px 10px !important; }
      .content { padding:26px 22px !important; }
      .footer { padding:22px !important; }
      h1 { font-size:27px !important; line-height:33px !important; }
      .bars { display:none !important; }
    }
  </style>
</head>
<body style="margin:0;padding:0;background:#f2f1ee">
  <div style="display:none;max-height:0;overflow:hidden;mso-hide:all">${description}</div>
  <table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" bgcolor="#f2f1ee">
    <tr><td class="outer" align="center" style="padding:36px 12px">
      <!--[if mso]><table role="presentation" width="540" cellpadding="0" cellspacing="0"><tr><td><![endif]-->
      <table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" bgcolor="#ffffff"
             style="max-width:540px;border:1px solid #e4e2dd;border-radius:18px;border-spacing:0">
        <tr><td class="content" align="left" style="padding:36px 40px 32px;font-family:Arial,Helvetica,sans-serif;color:#151517">
          <table role="presentation" cellpadding="0" cellspacing="0" border="0">
            <tr><td width="50" height="50" align="center" bgcolor="#141416" aria-hidden="true"
                    style="border-radius:12px;color:#faf9f6;font:800 37px/50px Arial,Helvetica,sans-serif;letter-spacing:-2px">h<span style="color:#ff712f;font-family:Georgia,serif">.</span></td></tr>
          </table>
          <h1 style="margin:28px 0 12px;font-size:32px;line-height:38px;letter-spacing:-1.2px">${title}</h1>
          <p style="margin:0 0 24px;color:#505055;font-size:16px;line-height:25px;overflow-wrap:anywhere;word-break:break-word">${description}</p>
          <table role="presentation" cellpadding="0" cellspacing="0" border="0">
            <tr><td bgcolor="#ff783d" align="center" style="border-radius:9px;mso-padding-alt:14px 22px">
              <a href="${link}" style="display:inline-block;padding:14px 22px;color:#19120e;text-decoration:none;font:bold 16px/20px Arial,Helvetica,sans-serif">${button}&nbsp;&nbsp;<span aria-hidden="true">&rarr;</span></a>
            </td></tr>
          </table>
          <p style="margin:14px 0 24px;color:#595960;font-size:14px;line-height:21px">This link expires in <strong>${linkExpirationFormatter(linkExpiration)}</strong>.</p>
          <p style="margin:0;padding-top:18px;border-top:1px solid #e8e6e2;color:#636368;font-size:14px;line-height:21px">${notice}</p>
        </td></tr>
        <tr><td class="footer" bgcolor="#141416" style="padding:24px 40px;border-radius:0 0 17px 17px">
          <table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0">
            <tr>
              <td align="left" style="font-family:Arial,Helvetica,sans-serif">
                <div style="color:#faf9f6;font-size:24px;line-height:29px;font-weight:800;letter-spacing:-1.3px">hyperlooms<span style="color:#ff712f;font-family:Georgia,serif">.</span></div>
                <div style="color:#c2c0bc;margin-top:4px;font-size:14px;line-height:20px">Big ideas. Shared power.</div>
              </td>
              <td class="bars" align="right" aria-hidden="true" style="font-size:0;line-height:0">
                <#list [6,12,22,34,24,14,20,32,42,30,16,10,18,26,16,8] as height>
                  <span style="display:inline-block;vertical-align:middle;width:3px;height:${height}px;margin-left:4px;border-radius:3px;background:<#if height gte 30>#ffac74<#elseif height gte 16>#ff7638<#else>#a84a25</#if>"></span>
                </#list>
              </td>
            </tr>
          </table>
        </td></tr>
      </table>
      <!--[if mso]></td></tr></table><![endif]-->
    </td></tr>
  </table>
</body>
</html>
</#macro>
