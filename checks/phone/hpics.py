import glob,os,sys
from PIL import Image
o=sys.argv[1]; os.makedirs(o,exist_ok=True); n=0
for f in glob.glob('/tmp/hpics/*.png'):
    p=f'{o}/{os.path.basename(f)[:-4]}.webp'; Image.open(f).convert('RGB').resize((608,832),Image.LANCZOS).save(p,quality=72,method=6); n+=os.path.getsize(p)
print(n)
