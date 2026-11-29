//go:build windows

package main

// A page that checks video support and plays a clip it records itself, so the test needs no media file.
// The result goes into the title: video:h264=probably;vp9=probably;webm=ok;mp4=ok
const stVideoPage = `<!doctype html><title>video loading</title><body><script>
(async()=>{
 const v=document.createElement('video'), r={};
 r.h264=v.canPlayType('video/mp4; codecs="avc1.42E01E, mp4a.40.2"');
 r.vp9=v.canPlayType('video/webm; codecs="vp9"');
 r.av1=v.canPlayType('video/mp4; codecs="av01.0.05M.08"');
 async function play(mime){
  try{
   if(!window.MediaRecorder||!MediaRecorder.isTypeSupported(mime))return 'unsupported';
   const c=document.createElement('canvas');c.width=160;c.height=90;const x=c.getContext('2d');
   const rec=new MediaRecorder(c.captureStream(30),{mimeType:mime}),ch=[];rec.ondataavailable=e=>ch.push(e.data);
   let n=0;const iv=setInterval(()=>{x.fillStyle='hsl('+(n*9%360)+',80%,50%)';x.fillRect(0,0,160,90);n++},33);
   rec.start(100);await new Promise(s=>setTimeout(s,1200));const done=new Promise(s=>rec.onstop=s);rec.stop();await done;clearInterval(iv);
   const el=document.createElement('video');el.muted=true;el.src=URL.createObjectURL(new Blob(ch,{type:mime}));document.body.appendChild(el);
   await el.play();await new Promise(s=>setTimeout(s,800));
   return (el.currentTime>0.3&&el.videoWidth===160)?'ok':'stuck'+el.currentTime;
  }catch(e){return 'err:'+e.name}
 }
 const webm=await play('video/webm;codecs=vp8'), mp4=await play('video/mp4;codecs=avc1');
 document.title='video:h264='+r.h264+';vp9='+r.vp9+';av1='+r.av1+';webm='+webm+';mp4='+mp4;
})();
</script>`
