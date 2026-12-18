<#macro action title description button>
<!doctype html>
<html lang="en"><body style="background:#111113;color:#fafafa;font-family:Arial,sans-serif;margin:0;padding:32px 16px">
  <div style="max-width:500px;margin:auto;background:#1a1a1d;border:1px solid #35353c;border-radius:14px;padding:32px">
    <strong style="color:#ff854f;font-size:19px">Hyperlooms</strong>
    <h1 style="font-size:27px;color:#fafafa;margin:30px 0 12px">${title}</h1>
    <p style="line-height:1.6;color:#d8d8e0">${description}</p>
    <a href="${link}" style="display:inline-block;background:#ff854f;color:#160f0b;padding:14px 22px;border-radius:8px;font-weight:bold;text-decoration:none;margin:10px 0">${button}</a>
    <p style="font-size:14px;color:#c2c2cb;line-height:1.6">This link expires in ${linkExpirationFormatter(linkExpiration)}. If you didn’t request this, you can ignore this email.</p>
  </div>
</body></html>
</#macro>
