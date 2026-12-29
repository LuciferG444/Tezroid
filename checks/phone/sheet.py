import sys
from PIL import Image
l=[Image.open(f'/tmp/shots/{n}.png').convert('RGB') for n in sys.argv[2:]]
w=sum(i.width for i in l)+10*(len(l)-1);h=max(i.height for i in l)
o=Image.new('RGB',(w,h),(255,0,255));x=0
for i in l:o.paste(i,(x,0));x+=i.width+10
o.save(f'/tmp/shots/{sys.argv[1]}.png')
