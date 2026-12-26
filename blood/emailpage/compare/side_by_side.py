"""Puts our picture of each sample beside Chromium's. side_by_side.py OUT_FOLDER, after run.sh and ours.sh."""
import glob,os,sys
from PIL import Image,ImageDraw,ImageFont
O=sys.argv[1]
D=os.path.join(os.path.dirname(os.path.abspath(__file__)),'results')
os.makedirs(D,exist_ok=True)
B=ImageFont.truetype('/usr/share/fonts/opentype/inter/Inter-Bold.otf',20)
R=ImageFont.truetype('/usr/share/fonts/opentype/inter/Inter-Regular.otf',17)
T={'01':'A short personal email','02':'Gmail reply, quote open','03':'Outlook reply, quote open','04':'Plain text','05':'Newsletter of nested tables','06':'Newsletter with @media','07':'Receipt','08':'Invitation','09':'Notification with a button','10':'Long Italian thread, quotes open','11':'Broken HTML'}
for n,t in T.items():
    x=sorted(glob.glob(f'{O}/go/{n}-*-light-700-open.png') or glob.glob(f'{O}/go/{n}-*-light-700.png'))[0]
    base=os.path.basename(x)
 ims=[]
    for look,w in(('light',700),('dark',380)):
        f=base.replace('light-700',f'{look}-{w}')
        for side,l in(('ours','Ours'),('go','Go page')):
            i=Image.open(f'{O}/{side}/{f}').convert('RGB')
 i=i.resize((i.width//2,i.height//2),Image.LANCZOS)
 ims.append((f'{l}, {look}, {w} wide',i))
    H=max(i.height for _,i in ims)+100
 W=sum(i.width+24 for _,i in ims)+24
    s=Image.new('RGB',(W,H),(205,203,199))
 d=ImageDraw.Draw(s)
 d.text((24,14),f'{int(n)}. {t}',font=B,fill=(25,25,25))
 X=24
    for l,i in ims: d.text((X,48),l,font=R,fill=(60,60,60))
 s.paste(i,(X,76))
 X+=i.width+24
    s.quantize(256,dither=Image.Dither.NONE).save(f'{D}/{n}.png')
