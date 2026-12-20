# Hyperlooms • Intel UHD Graphics 620 private test

Is test mein trusted Windows laptop par internet se ek chhota training job bhejkar dashboard par result check karenge. PCs alag Wi-Fi par ho sakte hain. Laptop ko Docker, public IP ya inbound port ki zarurat nahi hai.

## Workload kya hai?

Recipe batati hai kaunsa fixed program chalega. Job uska ek run hai, jisme input data, selected PC, time limit aur output file hoti hai. Is Intel preview mein sirf ek sample allowed hai. Agent ke andar PyTorch code packed hai. Dashboard se apni scripts, commands ya personal files nahi bhej sakte.

| Input | Target |
| --- | --- |
| 1 | 2 |
| 2 | 4 |
| 3 | 6 |
| 4 | 8 |

Model ek line seekhta hai, `prediction = weight × input + bias`. Har training round (epoch) mein chaaron examples ki galti se weight aur bias adjust hote hain. 20 rounds ke baad weight lagbhag **1.7583**, bias **0.5584** aur mean squared error **0.0751** aata hai. Input 5 par prediction lagbhag **9.35** banega. Exact 10 tak pahunchna is chhote test ki condition nahi hai.

UHD 620 system RAM share karta hai. Task Manager mein 7.9 GB shared dikhne par use dedicated VRAM mat samajhna. Agar RAM pehle se 82% occupied hai toh extra tabs aur heavy apps band karo, charger lagao aur sleep avoid karo. Python start hone mein actual calculation se zyada time lag sakta hai. Is demo se speed benchmark nahi milega. LLM fine-tuning aur image generation is build mein available nahi hain.

## Friend ke laptop par

1. Windows x64, working Intel UHD Graphics 620 driver, Python 3.11 x64 aur system drive par kam se kam 2 GiB free rakho. CMD mein `py -3.11 --version` check kar sakte ho.
2. Trusted source se private ZIP lo. Sender se SHA-256 alag se verify karo. Ye unsigned preview hai. Windows security warnings ko bypass mat karo. Purana agent chal raha ho toh uske console mein **Stop agent** karo.
3. ZIP ko **Extract All** karo. Dono EXE same folder mein rakho. **hyperlooms-launcher.exe** double-click karo. Local browser console khulega. Agar 0.7.0-private installer use kiya hai toh Start menu se Hyperlooms Provider kholo.
4. **Compatibility → Install runtime** chuno. Pehli baar lagbhag 230 MiB ka PyTorch aur DirectML download hoga. Pehle se compatible environment hai toh uska Python bhi select kar sakte ho. **Run GPU check** karo. 256 squares aur isi 20-round sample ka local test chalega. **Intel(R) UHD Graphics 620** par PASS chahiye. Wrong GPU, duplicate adapter ya failure aaye toh job allow mat karo. Radeon RX bhi ho toh woh pehle choose hota hai.
5. Owner apne [dashboard](https://hyperlooms.adrsk.com/console) mein **Machines → Link a machine → Create pairing code** kare. Owner poora fresh `HL2-` code friend ko privately de. Friend **Pairing → Pairing code → Connect this PC** mein paste kare. Pehle se sahi workspace mein paired ho toh skip karo. **Online** ka matlab agent connected hai. Sharing abhi off hai.
6. **Compatibility → Private GPU session → Details for operator review** kholo. Trusted owner ko model, check status, recipe hash aur **Operator device** line privately do. Password, device key, profile ya pairing code ka screenshot mat bhejo. Owner approval hone tak wait karo.
7. Approval ke baad **Allow one job** choose karke confirm karo. Intel ke liye VRAM field hidden hogi. Agar dedicated memory maangta hai toh version aur selected GPU check karo. Owner ko turant job bhejne ko bolo. Permission ek job ke liye, maximum 15 minutes hai. Script tumhare Windows user ke under chalti hai aur sandboxed nahi hai.
8. **Activity** mein progress dekho. Tab close karne par agent background mein chalta hai. **Stop agent** se local run aur sharing band kar sakte ho. Restart par dobara GPU check aur fresh consent chahiye.

## Local software ka map

| Section | Kaam |
| --- | --- |
| Overview | Connection, sharing status aur recent activity |
| Pairing | PC ko specific workspace se link karna |
| Compatibility | Runtime install/select, GPU test, operator details aur one-job consent |
| Hardware | Windows driver aur detected adapters |
| Activity | Connection, training, failure aur upload events |
| Stop agent | Local process aur current work rokna |

## Owner aur operator ke steps

1. **hl_core** ka backup lo. Existing Render core API par tested revision deploy karo. Agent 0.8.1 needs Flyway V5 for the corrected Intel adapter name. Flyway V4 shared-memory constraints aur `windows-directml-uhd620-linear-v1-test` register karega. API healthy hone aur Recipes mein Intel entry dikhne tak wait karo. Keycloak, auth DB aur public scheduler settings unchanged rakho. GoDaddy par tested `deploy/godaddy` branch pull karke preview check aur Publish to Live karne se Intel-specific labels dikhenge.
2. Paired PC aur local GPU check verify karo. Is release ke Intel recipe ka expected digest `sha256:7f101f7531b1a736909b99f5aea07331e176c32ee94d4ddc98e67322d7c707bd` hai. Ye ZIP ke checksum se alag hai.
3. Sirf Render **core API** par `HYPERLOOMS_LEASE_EXPIRY_ENABLED=true` aur `HYPERLOOMS_HOSTED_TRIAL_DEVICE=<node-uuid>:GPU-<adapter-uuid>` set karo. Second value mein exact reviewed **Operator device** paste karo. Ek waqt mein ek reviewed device hai. Koi aur job active ho toh approval switch mat karo. Save, deploy aur reconnect ke baad friend se step 7 karvao.
4. **Machines → friend ka PC → Send job**. Fixed sample confirm karo. Agent outbound HTTPS se job leta hai, GPU recheck karta hai, lease renew karta hai aur result upload karta hai. Server ki runtime limit 180 seconds hai. Runner 165 seconds ka local cutoff use karta hai.
5. **Job activity → SUCCEEDED → Training result → Download verified artifact**. Device `directml`, epochs 20 aur upar wale metrics match karo. Independent check ke liye downloaded JSON ke actual path ke saath ZIP ke folder mein CMD se `py check-directml-sample.py "path-to-result.json"` chalao. PASS ka matlab numbers reference se match hue. Result hash transfer integrity check karta hai. Ye remote hardware attestation nahi hai.
6. Check karo ki sharing off ho gayi aur bina fresh consent second job send nahi hoti. Trial complete hone par operator device approval hatao aur redeploy karo. Active leases reconcile hone tak expiry enabled rakho.

**Online lekin Send job missing?** Owner account, selected device, V4 recipe, passing GPU check aur current consent verify karo. Disconnect ke baad purani job ka status pehle dekho. RETRY_WAIT ho toh cancel karke nayi permission lo. Failed test ka job ID aur redacted error share karo.
